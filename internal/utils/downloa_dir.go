package utils

import (
	""
)


func DownloadDir(path, destDir string) error {
    entries, err := ListDir(path)
    // trate o err
    for _, e := range entries {
        switch e.Type {
        case "file":
            // baixe e.DownloadURL e salve em filepath.Join(destDir, e.Name)
        case "dir":
            // chame DownloadDir de novo (recursão), com um subdiretório no destino
        }
    }
    return nil
}