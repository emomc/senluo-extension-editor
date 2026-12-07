package senluo.mod___MOD_ID__.generated;

import com.google.gson.JsonArray;
import com.google.gson.JsonObject;
import com.google.gson.JsonParser;
import net.minecraft.resources.ResourceLocation;
import net.minecraft.sounds.SoundEvent;
import net.minecraft.world.effect.MobEffect;
import net.minecraft.world.effect.MobEffectInstance;
import net.minecraft.world.entity.LivingEntity;
import net.minecraft.world.entity.player.Player;
import net.minecraft.world.food.FoodProperties;
import net.minecraft.world.item.BlockItem;
import net.minecraft.world.item.Item;
import net.minecraft.world.item.ItemStack;
import net.minecraft.world.item.crafting.Ingredient;
import net.minecraft.world.level.Level;
import net.minecraft.world.level.block.Block;
import net.minecraftforge.common.brewing.BrewingRecipeRegistry;
import net.minecraftforge.common.crafting.CraftingHelper;
import net.minecraftforge.event.BuildCreativeModeTabContentsEvent;
import net.minecraftforge.eventbus.api.SubscribeEvent;
import net.minecraftforge.fml.ModList;
import net.minecraftforge.fml.common.Mod;
import net.minecraftforge.fml.event.lifecycle.FMLCommonSetupEvent;
import net.minecraftforge.fml.javafmlmod.FMLJavaModLoadingContext;
import net.minecraftforge.registries.DeferredRegister;
import net.minecraftforge.registries.ForgeRegistries;

import java.io.IOException;
import java.io.InputStreamReader;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.function.Supplier;

@Mod.EventBusSubscriber(modid = ProjectContent.MOD_ID, bus = Mod.EventBusSubscriber.Bus.MOD)
public final class ProjectContent {
    static final String MOD_ID = "__MOD_ID__";
    static final String COOKERY = "kaleidoscope_cookery";
    private static final JsonObject CONTENT = readCatalog();
    private static final Map<String, List<Supplier<? extends Item>>> TABS = new LinkedHashMap<>();

    static {
        var eventBus = FMLJavaModLoadingContext.get().getModEventBus();
        var items = new LinkedHashMap<String, DeferredRegister<Item>>();
        var blocks = new LinkedHashMap<String, DeferredRegister<Block>>();
        for (var element : entries("items")) {
            JsonObject definition = element.getAsJsonObject();
            String namespace = definition.get("namespace").getAsString();
            String id = definition.get("id").getAsString();
            String tab = definition.get("tab").getAsString();
            var registry = items.computeIfAbsent(namespace, key -> DeferredRegister.create(ForgeRegistries.ITEMS, key));
            Supplier<Item> item = registry.register(id, () -> new CatalogItem(definition));
            TABS.computeIfAbsent(tab, key -> new ArrayList<>()).add(item);
            int servings = definition.get("servings").getAsInt();
            if (servings > 0 && ModList.get().isLoaded(COOKERY)) {
                var blockRegistry = blocks.computeIfAbsent(namespace, key -> DeferredRegister.create(ForgeRegistries.BLOCKS, key));
                var platter = blockRegistry.register(id + "_platter", () -> cookeryPlate(servings, item));
                var plateItem = registry.register(id + "_platter", () -> new BlockItem(platter.get(), new Item.Properties().stacksTo(16)));
                TABS.get(tab).add(plateItem);
            }
        }
        blocks.values().forEach(registry -> registry.register(eventBus));
        items.values().forEach(registry -> registry.register(eventBus));
    }

    @SubscribeEvent
    public static void addToTabs(BuildCreativeModeTabContentsEvent event) {
        var entries = TABS.get(event.getTabKey().location().toString());
        if (entries != null) entries.forEach(event::accept);
    }

    @SubscribeEvent
    public static void registerBrewing(FMLCommonSetupEvent event) {
        event.enqueueWork(() -> {
            for (var entry : entries("brewing")) {
                JsonObject recipe = entry.getAsJsonObject();
                boolean loaded = true;
                for (var dependency : recipe.getAsJsonArray("requires")) {
                    loaded &= ModList.get().isLoaded(dependency.getAsString());
                }
                if (loaded) {
                    BrewingRecipeRegistry.addRecipe(Ingredient.fromJson(recipe.get("input")),
                            Ingredient.fromJson(recipe.get("ingredient")),
                            CraftingHelper.getItemStack(recipe.getAsJsonObject("result"), true));
                }
            }
        });
    }

    static JsonArray entries(String name) {
        return CONTENT.has(name) && CONTENT.get(name).isJsonArray() ? CONTENT.getAsJsonArray(name) : new JsonArray();
    }

    private static JsonObject readCatalog() {
        String path = "/assets/" + MOD_ID + "/senluo_content.json";
        var stream = ProjectContent.class.getResourceAsStream(path);
        if (stream == null) throw new IllegalStateException("Missing generated catalog " + path);
        try (var reader = new InputStreamReader(stream, StandardCharsets.UTF_8)) {
            return JsonParser.parseReader(reader).getAsJsonObject();
        } catch (IOException error) {
            throw new IllegalStateException("Unable to read " + path, error);
        }
    }

    private static Block cookeryPlate(int servings, Supplier<Item> serving) {
        try {
            var type = Class.forName("com.github.ysbbbbbb.kaleidoscopecookery.block.decoration.PlateBlock");
            return (Block) type.getConstructor(int.class, List.class).newInstance(servings, List.of(serving));
        } catch (ReflectiveOperationException error) {
            throw new IllegalStateException("Unable to create the Kaleidoscope Cookery platter", error);
        }
    }

    private static final class CatalogItem extends Item {
        private final JsonObject food;
        private final ResourceLocation container;

        private CatalogItem(JsonObject item) {
            super(properties(item));
            food = foodOf(item);
            String containerId = item.get("container").getAsString();
            container = containerId.isEmpty() ? null : ResourceLocation.tryParse(containerId);
        }

        private static JsonObject foodOf(JsonObject item) {
            return item.has("food") && item.get("food").isJsonObject() ? item.getAsJsonObject("food") : null;
        }

        private static Properties properties(JsonObject item) {
            var properties = new Properties().stacksTo(item.get("stack").getAsInt());
            JsonObject food = foodOf(item);
            if (food != null) {
                properties.food(new FoodProperties.Builder().nutrition(food.get("nutrition").getAsInt())
                        .saturationMod(food.get("saturation").getAsFloat()).build());
            }
            return properties;
        }

        @Override
        public int getUseDuration(ItemStack stack) {
            return food == null ? super.getUseDuration(stack) : food.get("ticks").getAsInt();
        }

        @Override
        public SoundEvent getEatingSound() {
            if (food != null && !food.get("sound").getAsString().isEmpty()) {
                var sound = ForgeRegistries.SOUND_EVENTS.getValue(ResourceLocation.tryParse(food.get("sound").getAsString()));
                if (sound != null) return sound;
            }
            return super.getEatingSound();
        }

        @Override
        public ItemStack finishUsingItem(ItemStack stack, Level level, LivingEntity eater) {
            var remaining = super.finishUsingItem(stack, level, eater);
            if (food == null || level.isClientSide) return remaining;
            if (food.get("effects").isJsonArray()) {
                for (var value : food.getAsJsonArray("effects")) {
                    var definition = value.getAsJsonObject();
                    MobEffect effect = ForgeRegistries.MOB_EFFECTS.getValue(ResourceLocation.tryParse(definition.get("id").getAsString()));
                    if (effect != null && level.random.nextFloat() < definition.get("probability").getAsFloat()) {
                        eater.addEffect(new MobEffectInstance(effect, definition.get("duration").getAsInt(), definition.get("amplifier").getAsInt()));
                    }
                }
            }
            if (container == null || eater instanceof Player player && player.getAbilities().instabuild) return remaining;
            if (!ForgeRegistries.ITEMS.containsKey(container)) return remaining;
            Item empty = ForgeRegistries.ITEMS.getValue(container);
            ItemStack returned = new ItemStack(empty);
            if (remaining.isEmpty()) return returned;
            if (eater instanceof Player player) {
                if (!player.getInventory().add(returned)) player.drop(returned, false);
            } else {
                eater.spawnAtLocation(returned);
            }
            return remaining;
        }
    }
}
