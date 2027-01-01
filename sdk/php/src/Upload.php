<?php

declare(strict_types=1);

namespace Tract;

/** A file to send. */
final class Upload
{
    public function __construct(public readonly string $name, public readonly string $data)
    {
    }

    public static function from(string $path): self
    {
        $data = is_file($path) ? file_get_contents($path) : false;
        if ($data === false) {
            throw new \InvalidArgumentException("{$path} could not be read");
        }

        return new self(basename($path), $data);
    }
}
