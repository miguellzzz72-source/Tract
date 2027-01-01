package dev.pages.tractledger;

import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;

/** A file to send. */
public record Upload(String name, byte[] data) {
    public static Upload of(Path path) throws IOException {
        return new Upload(path.getFileName().toString(), Files.readAllBytes(path));
    }
}
