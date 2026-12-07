package senluo.jeitest;

import com.google.gson.Gson;
import com.google.gson.JsonObject;
import mezz.jei.api.IModPlugin;
import mezz.jei.api.JeiPlugin;
import mezz.jei.api.constants.RecipeTypes;
import mezz.jei.api.recipe.IRecipeManager;
import mezz.jei.api.recipe.category.IRecipeCategory;
import mezz.jei.api.runtime.IJeiRuntime;
import mezz.jei.api.runtime.IRecipesGui;
import net.minecraft.client.Minecraft;
import net.minecraft.client.Screenshot;
import net.minecraft.client.gui.screens.Screen;
import net.minecraft.client.gui.screens.TitleScreen;
import net.minecraft.core.registries.Registries;
import net.minecraft.resources.ResourceLocation;
import net.minecraft.world.Difficulty;
import net.minecraft.world.item.ItemStack;
import net.minecraft.world.item.crafting.Ingredient;
import net.minecraft.world.item.crafting.Recipe;
import net.minecraft.world.level.GameRules;
import net.minecraft.world.level.GameType;
import net.minecraft.world.level.LevelSettings;
import net.minecraft.world.level.WorldDataConfiguration;
import net.minecraft.world.level.levelgen.WorldOptions;
import net.minecraft.world.level.levelgen.presets.WorldPresets;
import net.minecraftforge.client.event.ScreenEvent;
import net.minecraftforge.common.MinecraftForge;
import net.minecraftforge.common.crafting.CraftingHelper;
import net.minecraftforge.event.TickEvent;
import net.minecraftforge.fml.ModList;
import net.minecraftforge.fml.common.Mod;

import java.io.IOException;
import java.nio.file.AtomicMoveNotSupportedException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.StandardCopyOption;
import java.time.Duration;
import java.util.Arrays;
import java.util.List;

@Mod(RecipeTestClient.MOD_ID)
public final class RecipeTestClient {
    public static final String MOD_ID = "__RUNNER_MOD_ID__";
    private static final Gson JSON = new Gson();
    private static final long STARTUP_TIMEOUT = Duration.ofMinutes(3).toNanos();
    private static final long SCREEN_TIMEOUT = Duration.ofSeconds(15).toNanos();
    private static IJeiRuntime jei;

    private final long started = System.nanoTime();
    private final Path directory;
    private final Target[] targets;
    private boolean openedWorld;
    private boolean ready;
    private boolean finished;
    private int index;
    private Screen recipeScreen;
    private long screenOpened;
    private int renderedFrames;
    private String category;

    private record Target(String id, String file, String category, JsonObject brewing, List<String> requires) {}
    private record Outcome(String id, String category, String error, String detail) {}

    public RecipeTestClient() throws IOException {
        Path request = Path.of(System.getProperty("senluo.jei.request"));
        directory = request.getParent();
        try (var file = Files.newBufferedReader(request)) {
            targets = JSON.fromJson(file, Target[].class);
        }
        Files.createDirectories(directory.resolve("status"));
        MinecraftForge.EVENT_BUS.addListener(this::clientTick);
        MinecraftForge.EVENT_BUS.addListener(this::rendered);
    }

    @JeiPlugin
    public static final class RuntimeHook implements IModPlugin {
        @Override public ResourceLocation getPluginUid() { return new ResourceLocation(MOD_ID, "recipe_test"); }
        @Override public void onRuntimeAvailable(IJeiRuntime runtime) { jei = runtime; }
        @Override public void onRuntimeUnavailable() { jei = null; }
    }

    private void clientTick(TickEvent.ClientTickEvent event) {
        if (event.phase != TickEvent.Phase.END || finished) return;
        Minecraft client = Minecraft.getInstance();
        if (index == targets.length) {
            finished = true;
            client.stop();
            return;
        }
        if (recipeScreen != null) {
            if (System.nanoTime() - screenOpened > SCREEN_TIMEOUT) record(null, "screen_timeout", null);
            return;
        }
        if (!openedWorld && client.screen instanceof TitleScreen && client.getOverlay() == null) {
            openedWorld = true;
            var settings = new LevelSettings("JEI 自动测试", GameType.CREATIVE, false, Difficulty.PEACEFUL, true,
                    new GameRules(), WorldDataConfiguration.DEFAULT);
            client.createWorldOpenFlows().createFreshLevel("senluo-jei-test", settings,
                    new WorldOptions(12001L, false, false), registries -> registries.registryOrThrow(Registries.WORLD_PRESET)
                            .getOrThrow(WorldPresets.FLAT).createWorldDimensions());
            return;
        }
        if (client.player == null || client.level == null || client.getOverlay() != null || jei == null
                || (!ready && client.screen != null)) {
            if (System.nanoTime() - started > STARTUP_TIMEOUT) {
                while (index < targets.length) record(null, "startup_timeout", null);
            }
            return;
        }
        ready = true;

        Target target = targets[index];
        try {
            openRecipe(client, target);
        } catch (RuntimeException failure) {
            failure.printStackTrace();
            record(null, "render", failure.getMessage());
        }
    }

    private void openRecipe(Minecraft client, Target target) {
        if (target.requires() != null) {
            var missing = target.requires().stream().filter(mod -> !ModList.get().isLoaded(mod)).toList();
            if (!missing.isEmpty()) {
                record(null, "dependency", String.join(", ", missing));
                return;
            }
        }
        IRecipeManager manager = jei.getRecipeManager();
        IRecipesGui gui = jei.getRecipesGui();
        ResourceLocation id = new ResourceLocation(target.id());
        if (target.brewing() != null) {
            category = showBrewing(manager, gui, target.brewing());
            if (category == null) {
                record(null, "brewing_unlisted", null);
                return;
            }
        } else {
            if (client.level.getRecipeManager().byKey(id).isEmpty()) {
                record(null, "not_loaded", null);
                return;
            }
            category = showExact(manager, gui, id, target.category());
            if (category == null) {
                record(null, "not_in_jei", null);
                return;
            }
        }
        if (client.screen != (Object) gui) {
            record(null, "render", "JEI recipe screen did not open");
            return;
        }
        recipeScreen = client.screen;
        screenOpened = System.nanoTime();
        renderedFrames = 0;
    }

    private static String showExact(IRecipeManager manager, IRecipesGui gui, ResourceLocation id, String requestedCategory) {
        for (var candidate : manager.createRecipeCategoryLookup().get().toList()) {
            String categoryId = candidate.getRecipeType().getUid().toString();
            if ((requestedCategory == null || requestedCategory.equals(categoryId)) && showExact(manager, gui, candidate, id)) {
                return categoryId;
            }
        }
        return null;
    }

    private static <R> boolean showExact(IRecipeManager manager, IRecipesGui gui, IRecipeCategory<R> category, ResourceLocation id) {
        var recipe = manager.createRecipeLookup(category.getRecipeType()).get()
                .filter(candidate -> id.equals(candidate instanceof Recipe<?> nativeRecipe
                        ? nativeRecipe.getId() : category.getRegistryName(candidate)))
                .findFirst();
        recipe.ifPresent(found -> gui.showRecipes(category, List.of(found), List.of()));
        return recipe.isPresent();
    }

    // Forge's brewing registry stores ingredient signatures instead of recipe IDs.
    private static String showBrewing(IRecipeManager manager, IRecipesGui gui, JsonObject fields) {
        Ingredient input = Ingredient.fromJson(fields.get("input"));
        Ingredient ingredient = Ingredient.fromJson(fields.get("ingredient"));
        ItemStack output = CraftingHelper.getItemStack(fields.getAsJsonObject("result"), true);
        var match = manager.createRecipeLookup(RecipeTypes.BREWING).get()
                .filter(recipe -> ItemStack.matches(output, recipe.getPotionOutput())
                        && sameStacks(input, recipe.getPotionInputs()) && sameStacks(ingredient, recipe.getIngredients()))
                .findFirst();
        if (match.isEmpty()) return null;
        gui.showRecipes(manager.getRecipeCategory(RecipeTypes.BREWING), List.of(match.get()), List.of());
        return RecipeTypes.BREWING.getUid().toString();
    }

    private static boolean sameStacks(Ingredient ingredient, List<ItemStack> displayed) {
        List<ItemStack> expected = Arrays.asList(ingredient.getItems());
        return !expected.isEmpty() && !displayed.isEmpty()
                && expected.stream().allMatch(stack -> containsStack(displayed, stack))
                && displayed.stream().allMatch(stack -> containsStack(expected, stack));
    }

    private static boolean containsStack(List<ItemStack> stacks, ItemStack expected) {
        return stacks.stream().anyMatch(stack -> ItemStack.isSameItemSameTags(stack, expected));
    }

    private void rendered(ScreenEvent.Render.Post event) {
        if (recipeScreen == null || event.getScreen() != recipeScreen || Minecraft.getInstance().getOverlay() != null) return;
        if (++renderedFrames < 3) return;

        Path output = directory.resolve(targets[index].file());
        try {
            event.getGuiGraphics().flush();
            try (var image = Screenshot.takeScreenshot(Minecraft.getInstance().getMainRenderTarget())) {
                Path partial = output.resolveSibling(output.getFileName() + ".part");
                image.writeToFile(partial);
                Files.move(partial, output, StandardCopyOption.REPLACE_EXISTING);
            }
        } catch (IOException | RuntimeException failure) {
            failure.printStackTrace();
            record(null, "render", failure.getMessage());
            return;
        }
        record(category, null, null);
    }

    private void record(String categoryId, String error, String detail) {
        Target target = targets[index];
        Path output = directory.resolve("status").resolve(target.file() + ".json");
        try {
            Path partial = output.resolveSibling(output.getFileName() + ".part");
            Files.writeString(partial, JSON.toJson(new Outcome(target.id(), categoryId, error, detail)));
            try {
                Files.move(partial, output, StandardCopyOption.ATOMIC_MOVE);
            } catch (AtomicMoveNotSupportedException ignored) {
                Files.move(partial, output);
            }
        } catch (IOException failure) {
            throw new IllegalStateException("Unable to record recipe test result for " + target.id(), failure);
        }
        System.out.println("Senluo JEI " + target.id() + " " + (error == null ? categoryId + " -> " + target.file() : error));
        recipeScreen = null;
        index++;
    }
}
