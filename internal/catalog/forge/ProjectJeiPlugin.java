package senluo.mod___MOD_ID__.generated;

import mezz.jei.api.IModPlugin;
import mezz.jei.api.JeiPlugin;
import mezz.jei.api.constants.VanillaTypes;
import mezz.jei.api.forge.ForgeTypes;
import mezz.jei.api.gui.builder.IRecipeLayoutBuilder;
import mezz.jei.api.gui.drawable.IDrawable;
import mezz.jei.api.gui.ingredient.IRecipeSlotsView;
import mezz.jei.api.helpers.IGuiHelper;
import mezz.jei.api.recipe.IFocusGroup;
import mezz.jei.api.recipe.RecipeType;
import mezz.jei.api.recipe.category.IRecipeCategory;
import mezz.jei.api.registration.IExtraIngredientRegistration;
import mezz.jei.api.registration.IIngredientAliasRegistration;
import mezz.jei.api.registration.IRecipeCatalystRegistration;
import mezz.jei.api.registration.IRecipeCategoryRegistration;
import mezz.jei.api.registration.IRecipeRegistration;
import net.minecraft.client.Minecraft;
import net.minecraft.client.gui.GuiGraphics;
import net.minecraft.network.chat.Component;
import net.minecraft.resources.ResourceLocation;
import net.minecraft.world.item.Item;
import net.minecraft.world.item.ItemStack;
import net.minecraft.world.item.Items;
import net.minecraft.world.item.crafting.CampfireCookingRecipe;
import net.minecraft.world.level.material.Fluids;
import net.minecraftforge.fml.ModList;
import net.minecraftforge.fluids.FluidStack;
import net.minecraftforge.registries.ForgeRegistries;

import java.util.HashSet;
import java.util.ArrayList;
import java.util.List;
import java.util.Set;

@JeiPlugin
public final class ProjectJeiPlugin implements IModPlugin {
    private static final RecipeType<CampfireCookingRecipe> SHAWARMA =
            RecipeType.create(ProjectContent.MOD_ID, "shawarma", CampfireCookingRecipe.class);
    private static final ResourceLocation SPIT = ResourceLocation.tryParse(ProjectContent.COOKERY + ":shawarma_spit");

    @Override
    public ResourceLocation getPluginUid() {
        return ResourceLocation.tryParse(ProjectContent.MOD_ID + ":senluo_recipes");
    }

    private boolean usesShawarma() {
        return ModList.get().isLoaded(ProjectContent.COOKERY) && !ProjectContent.entries("shawarma").isEmpty() && ForgeRegistries.ITEMS.containsKey(SPIT);
    }

    @Override
    public void registerExtraIngredients(IExtraIngredientRegistration registration) {
        registration.addExtraItemStacks(outputItems());
        registration.addExtraIngredients(ForgeTypes.FLUID_STACK, outputFluids());
    }

    @Override
    public void registerIngredientAliases(IIngredientAliasRegistration registration) {
        for (var stack : outputItems()) {
            registration.addAlias(VanillaTypes.ITEM_STACK, stack, ForgeRegistries.ITEMS.getKey(stack.getItem()).toString());
        }
        for (var stack : outputFluids()) {
            registration.addAlias(ForgeTypes.FLUID_STACK, stack, ForgeRegistries.FLUIDS.getKey(stack.getFluid()).toString());
        }
    }

    private static List<ItemStack> outputItems() {
        List<ItemStack> items = new ArrayList<>();
        for (var output : ProjectContent.entries("jei_item_outputs")) {
            var item = ForgeRegistries.ITEMS.getValue(ResourceLocation.tryParse(output.getAsString()));
            if (item != null && item != Items.AIR) {
                items.add(new ItemStack(item));
            }
        }
        return items;
    }

    private static List<FluidStack> outputFluids() {
        List<FluidStack> fluids = new ArrayList<>();
        for (var output : ProjectContent.entries("jei_fluid_outputs")) {
            var fluid = ForgeRegistries.FLUIDS.getValue(ResourceLocation.tryParse(output.getAsString()));
            if (fluid != null && fluid != Fluids.EMPTY) {
                fluids.add(new FluidStack(fluid, 1000));
            }
        }
        return fluids;
    }

    @Override
    public void registerCategories(IRecipeCategoryRegistration registration) {
        if (usesShawarma()) {
            registration.addRecipeCategories(new ShawarmaCategory(registration.getJeiHelpers().getGuiHelper(), ForgeRegistries.ITEMS.getValue(SPIT)));
        }
    }

    @Override
    public void registerRecipeCatalysts(IRecipeCatalystRegistration registration) {
        if (usesShawarma()) registration.addRecipeCatalysts(SHAWARMA, ForgeRegistries.ITEMS.getValue(SPIT));
    }

    @Override
    public void registerRecipes(IRecipeRegistration registration) {
        var level = Minecraft.getInstance().level;
        if (!usesShawarma() || level == null) return;
        Set<String> authored = new HashSet<>();
        for (var id : ProjectContent.entries("shawarma")) authored.add(id.getAsString());
        var recipes = level.getRecipeManager().getAllRecipesFor(net.minecraft.world.item.crafting.RecipeType.CAMPFIRE_COOKING);
        registration.addRecipes(SHAWARMA, recipes.stream().filter(recipe -> authored.contains(recipe.getId().toString())).toList());
    }

    private record ShawarmaCategory(IGuiHelper gui, Item spit) implements IRecipeCategory<CampfireCookingRecipe> {
        @Override public RecipeType<CampfireCookingRecipe> getRecipeType() { return SHAWARMA; }
        @Override public Component getTitle() { return Component.translatable("senluo." + ProjectContent.MOD_ID + ".jei.shawarma"); }
        @Override public IDrawable getIcon() { return gui.createDrawableItemLike(spit); }
        @Override public int getWidth() { return 104; }
        @Override public int getHeight() { return 42; }

        @Override
        public void setRecipe(IRecipeLayoutBuilder layout, CampfireCookingRecipe recipe, IFocusGroup focuses) {
            layout.addInputSlot(10, 4).setStandardSlotBackground().addIngredients(recipe.getIngredients().get(0));
            var level = Minecraft.getInstance().level;
            if (level != null) layout.addOutputSlot(77, 4).setOutputSlotBackground().addItemStack(recipe.getResultItem(level.registryAccess()));
        }

        @Override
        public void draw(CampfireCookingRecipe recipe, IRecipeSlotsView slots, GuiGraphics graphics, double mouseX, double mouseY) {
            var font = Minecraft.getInstance().font;
            graphics.drawString(font, "→", 46, 8, 0xff39493e, false);
            graphics.drawString(font, Component.translatable("senluo." + ProjectContent.MOD_ID + ".jei.duration", recipe.getCookingTime()), 10, 29, 0xff444e48, false);
        }
    }
}
