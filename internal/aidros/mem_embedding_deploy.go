package aidros

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

var embeddingDeploy sync.Mutex
var embeddingDeployNote = ""

func embeddingEncoderReady(c embeddingConfig) bool {
	return c.Provider == "transformers" || isFile(c.Bin)
}

func embeddingDeployAvis() string {
	embeddingDeploy.Lock()
	defer embeddingDeploy.Unlock()
	return embeddingDeployNote
}

func setEmbeddingDeployAvis(avis string) {
	embeddingDeploy.Lock()
	embeddingDeployNote = avis
	embeddingDeploy.Unlock()
}

func embeddingDeployEncoder() bool {
	if testing.Testing() {
		return false
	}
	bin, err := engineEnsure(
		func(s string) { fmt.Fprintln(os.Stderr, "[aidros encodeur]   "+s) },
		func(s string) { fmt.Fprintln(os.Stderr, "[aidros encodeur] llama.cpp : "+s) },
	)
	if err != nil {
		setEmbeddingDeployAvis("moteur llama.cpp non installé : " + err.Error())
		return false
	}
	if bin == "" {
		setEmbeddingDeployAvis("moteur llama.cpp installé sans binaire reconnu")
		return false
	}
	c := readEmbeddingDefaults()
	if isFile(c.Bin) {
		setEmbeddingDeployAvis("")
		return false
	}
	c.Bin = bin
	if err := saveEmbeddingConfig(c); err != nil {
		setEmbeddingDeployAvis("emplacement de l'encodeur non retenu : " + err.Error())
		return false
	}
	setEmbeddingDeployAvis("")
	c = readEmbeddingConfig()
	if !c.Enabled || c.Provider == "transformers" {
		return true
	}
	root, _ := filepath.Abs(memoryDir())
	queueEmbeddingIndex(root, c)
	return true
}
