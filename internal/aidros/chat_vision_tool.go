package aidros

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
)

const maxVisionBytes = 12 << 20

func toolSeeImage(ctx context.Context, path string) (string, map[string]any) {
	if !visionEnabled() {
		return "[erreur] la vision n'est pas active sur ce modèle — impossible de voir une image", nil
	}
	if path == "" {
		return "[erreur] chemin de fichier manquant", nil
	}
	abs := resolveSpacePath(ctx, path)
	if msg := guardSpacePath(ctx, abs); msg != "" {
		return msg, nil
	}
	mime := imageMime(abs)
	if mime == "" {
		return "[erreur] format non reconnu comme image (attendu : png, jpg, gif, webp, bmp)", nil
	}
	st, err := os.Stat(abs)
	if err != nil {
		return "[erreur] fichier introuvable : " + path, nil
	}
	if st.IsDir() {
		return "[erreur] c'est un dossier, pas une image : " + path, nil
	}
	if st.Size() > maxVisionBytes {
		return fmt.Sprintf("[erreur] image trop lourde (%s, max %s)", humanBytes(st.Size()), humanBytes(maxVisionBytes)), nil
	}
	b, err := os.ReadFile(abs)
	if err != nil {
		return "[erreur] lecture impossible : " + err.Error(), nil
	}
	b, mime = prepareImageForModel(b, mime)
	return "[ok] image chargée : " + filepath.Base(abs), imageURLPart(b, mime)
}

func imageURLPart(b []byte, mime string) map[string]any {
	return map[string]any{
		"type": "image_url",
		"image_url": map[string]any{
			"url": "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(b),
		},
	}
}
