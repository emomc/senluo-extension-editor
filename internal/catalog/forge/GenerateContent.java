package senluo.datagen;

import com.google.common.hash.Hashing;
import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import com.google.gson.JsonParser;
import net.minecraft.data.CachedOutput;
import net.minecraft.data.DataProvider;
import net.minecraftforge.data.event.GatherDataEvent;
import net.minecraftforge.fml.common.Mod;
import net.minecraftforge.fml.javafmlmod.FMLJavaModLoadingContext;

import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.Base64;
import java.util.concurrent.CompletableFuture;

@Mod("senluo_content_datagen")
public final class GenerateContent {
    public GenerateContent() {
        FMLJavaModLoadingContext.get().getModEventBus().addListener(this::gather);
    }

    private void gather(GatherDataEvent event) {
        var source = Path.of(System.getProperty("senluo.catalog"));
        var textures = Path.of(System.getProperty("senluo.textures"));
        var generator = event.getGenerator();
        var output = generator.getPackOutput().getOutputFolder().toAbsolutePath().normalize();
        try (var reader = Files.newBufferedReader(source)) {
            var snapshot = JsonParser.parseReader(reader).getAsJsonObject();
            generator.addProvider(true, new Resources(snapshot.getAsJsonObject("forge"), textures, output));
        } catch (IOException error) {
            throw new IllegalStateException("Unable to read the editor catalog", error);
        }
    }

    private record Resources(JsonObject plan, Path textures, Path output) implements DataProvider {

    @Override
    public CompletableFuture<?> run(CachedOutput cache) {
        var writes = new ArrayList<CompletableFuture<?>>();
        for (var entry : plan.getAsJsonObject("documents").entrySet()) {
            writes.add(DataProvider.saveStable(cache, entry.getValue(), outputPath(entry.getKey())));
        }
        try {
            for (var entry : plan.getAsJsonObject("textures").entrySet()) {
                byte[] image = textureBytes(entry.getValue());
                cache.writeIfNeeded(outputPath(entry.getKey()), image, Hashing.sha1().hashBytes(image));
            }
        } catch (IOException error) {
            return CompletableFuture.failedFuture(error);
        }
        return CompletableFuture.allOf(writes.toArray(CompletableFuture[]::new));
    }

    private Path outputPath(String name) {
        Path target = output.resolve(name).normalize();
        if (!target.startsWith(output) || !name.startsWith("assets/") && !name.startsWith("data/")) {
            throw new IllegalArgumentException("Invalid generated resource: " + name);
        }
        return target;
    }

    private byte[] textureBytes(JsonElement reference) throws IOException {
        String key = reference.getAsString();
        if (key.startsWith("data:")) return Base64.getDecoder().decode(key.substring(5));
        if (!key.matches("[a-f0-9]{64}")) throw new IOException("Invalid project texture: " + key);
        return Files.readAllBytes(textures.resolve(key + ".png"));
    }

    @Override
    public String getName() {
        return "Senluo item, model, language and recipe resources";
    }
    }
}
