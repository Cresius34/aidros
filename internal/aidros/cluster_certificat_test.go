package aidros

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestClePriveeSeRelitEtNeSeRedelivrePas(t *testing.T) {
	testHome(t)

	if clePriveePresente() {
		t.Fatal("une clé privée est déjà sur ce disque avant toute génération")
	}

	cle, e := clePriveeDuNoeud()
	if e != nil {
		t.Fatalf("aucune clé privée n'a été générée : %s — %s", e.Code, e.Message)
	}
	if cle == nil {
		t.Fatal("la clé privée est nulle")
	}
	premiersBruts, errBruts := cle.Bytes()
	if errBruts != nil || len(premiersBruts) == 0 {
		t.Fatalf("la clé privée ne se chiffre pas : %v", errBruts)
	}
	if !clePriveePresente() {
		t.Fatal("la clé n'a pas été écrite sur le disque : elle vit dans la mémoire du seul processus")
	}

	relu, e := clePriveeDuNoeud()
	if e != nil {
		t.Fatalf("la clé privée ne se relit pas : %s — %s", e.Code, e.Message)
	}
	reluBruts, errRelu := relu.Bytes()
	if errRelu != nil {
		t.Fatalf("la clé relue ne se chiffre pas : %v", errRelu)
	}
	if !bytes.Equal(premiersBruts, reluBruts) {
		t.Error("deux lectures ont rendu deux clés différentes : la machine changerait d'identité à chaque redémarrage")
	}
}

func TestClePriveeNonFideleEstRefusee(t *testing.T) {
	testHome(t)

	if _, e := clePriveeDuNoeud(); e != nil {
		t.Fatal(e.Code)
	}

	corrompu := strings.ReplaceAll(getStr(bkCluster, clePriveeNoeud), "\n", "\r\n")
	if corrompu == getStr(bkCluster, clePriveeNoeud) {
		t.Fatal("le PEM stocké ne contient pas de saut de ligne : la corruption n'a rien à montrer")
	}
	if err := putStr(bkCluster, clePriveeNoeud, corrompu); err != nil {
		t.Fatal(err)
	}

	cle, e := clePriveeDuNoeud()
	if e == nil {
		t.Fatal("un bloc PEM non canonique a été accepté sans un mot : la clé relue n'est pas la clé écrite")
	}
	if e.Code != "cle_privee_non_fidele" {
		t.Errorf("refus %q, attendu cle_privee_non_fidele : %s", e.Code, e.Message)
	}
	if e.Recu == "" || e.Attendu == "" {
		t.Errorf("le refus ne nomme ni ce qu'il a reçu ni ce qu'il attend : recu=%q attendu=%q", e.Recu, e.Attendu)
	}
	if cle == nil {
		t.Error("aucune clé rendue à côté du refus : l'appelant ne peut rien en faire")
	}
}

func TestCertificatIndividuelDuNoeud(t *testing.T) {
	testHome(t)

	n, err := noeudDuJour()
	if err != nil {
		t.Fatal(err)
	}

	pemCert, empreinte, e := certificatDuNoeud(n.NodeID)
	if e != nil {
		t.Fatalf("aucun certificat délivré : %s — %s", e.Code, e.Message)
	}
	if len(empreinte) != 64 {
		t.Errorf("l'empreinte du certificat fait %d caractères, attendu 64 hexadécimaux", len(empreinte))
	}

	bloc, _ := pem.Decode([]byte(pemCert))
	if bloc == nil || bloc.Type != "CERTIFICATE" {
		t.Fatalf("le certificat rendu n'est pas un bloc PEM CERTIFICATE : %q", pemCert)
	}
	cert, err := x509.ParseCertificate(bloc.Bytes)
	if err != nil {
		t.Fatalf("le certificat ne se parse pas : %v", err)
	}
	if cert.Subject.CommonName != n.NodeID {
		t.Errorf("le certificat porte %q, le nœud est %q", cert.Subject.CommonName, n.NodeID)
	}
	if cert.NotAfter.Before(time.Now().UTC()) {
		t.Error("le certificat est déjà hors service à sa délivrance")
	}
	if cert.NotAfter.Before(time.Now().UTC().Add(300 * 24 * time.Hour)) {
		t.Errorf("le certificat expire le %s : moins d'un an de validité, ce sera une panne programmée", cert.NotAfter.Format("2006-01-02"))
	}
	if date := certificatExpireLe(pemCert); date == "" {
		t.Error("la date d'expiration n'est pas lisible depuis le certificat rendu")
	}

	relu, memeEmpreinte, e := certificatDuNoeud(n.NodeID)
	if e != nil {
		t.Fatalf("le certificat ne se relit pas : %s", e.Code)
	}
	if relu != pemCert || memeEmpreinte != empreinte {
		t.Error("deux appels ont délivré deux certificats : il se redélivre à chaque fois")
	}
}

func TestCertificatRefuseUnNodeIDVideEtUnCertificatEtranger(t *testing.T) {
	testHome(t)

	if _, _, e := certificatDuNoeud("   "); e == nil || e.Code != "node_id_manquant" {
		t.Error("un identifiant vide doit être refusé, et le dire")
	} else if e.Recu == "" || e.Attendu == "" {
		t.Error("le refus ne nomme ni ce qu'il a reçu ni ce qu'il attend")
	}

	n, err := noeudDuJour()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, e := certificatDuNoeud(n.NodeID); e != nil {
		t.Fatal(e.Code)
	}

	autre, empreinte, e := certificatDuNoeud("un-autre-noeud-que-celui-ci")
	if e == nil {
		t.Fatal("le certificat d'un nœud a été rendu pour un autre identifiant : l'identité ne se vérifie pas")
	}
	if e.Code != "certificat_d_un_autre_noeud" {
		t.Errorf("refus %q, attendu certificat_d_un_autre_noeud : %s", e.Code, e.Message)
	}
	if e.Recu != n.NodeID || e.Attendu != "un-autre-noeud-que-celui-ci" {
		t.Errorf("le refus ne nomme pas les deux identifiants : recu=%q attendu=%q", e.Recu, e.Attendu)
	}
	if autre != "" || empreinte != "" {
		t.Error("un certificat a été rendu sur un refus")
	}
}

func TestClePriveeJamaisRendue(t *testing.T) {
	testHome(t)

	n, err := noeudDuJour()
	if err != nil {
		t.Fatal(err)
	}
	pemCert, _, e := certificatDuNoeud(n.NodeID)
	if e != nil {
		t.Fatal(e.Code)
	}
	if !clePriveePresente() {
		t.Fatal("aucune clé privée sur le disque")
	}

	brutPrive := getStr(bkCluster, clePriveeNoeud)
	if !strings.Contains(brutPrive, "EC PRIVATE KEY") {
		t.Error("la clé privée n'est pas stockée comme bloc EC PRIVATE KEY")
	}
	if strings.Contains(pemCert, "PRIVATE KEY") {
		t.Error("la clé privée est passée dans le certificat : il part chez le Hub")
	}

	blocPrive, _ := pem.Decode([]byte(brutPrive))
	if blocPrive == nil {
		t.Fatal("le PEM de la clé privée ne se décode pas")
	}
	if _, err := x509.ParseECPrivateKey(blocPrive.Bytes); err != nil {
		t.Fatalf("le bloc privé n'est pas une clé EC : %v", err)
	}

	carte := map[string]any{
		"node_id":    n.NodeID,
		"certificat": pemCert,
		"cle_privee": brutPrive,
	}
	reduit := clusterSansSecrets(carte)
	if _, ok := reduit["cle_privee"]; ok {
		t.Error("« cle_privee » traverse le réducteur : la clé sortirait vers l'interface")
	}
	if _, ok := reduit["certificat"]; !ok {
		t.Error("le certificat est écarté alors qu'il est fait pour être partagé")
	}

	blocPublic, _ := pem.Decode([]byte(pemCert))
	if blocPublic == nil {
		t.Fatal("le PEM du certificat ne se décode pas")
	}
	certPublic, err := x509.ParseCertificate(blocPublic.Bytes)
	if err != nil {
		t.Fatalf("le certificat public ne se parse pas : %v", err)
	}
	cle, e := clePriveeDuNoeud()
	if e != nil {
		t.Fatal(e.Code)
	}
	cleDuCert, ok := certPublic.PublicKey.(*ecdsa.PublicKey)
	if !ok {
		t.Fatal("la clé du certificat n'est pas une clé EC")
	}
	brutsDuCert, errEnc := cleDuCert.Bytes()
	if errEnc != nil {
		t.Fatalf("la clé du certificat ne se chiffre pas : %v", errEnc)
	}
	brutsDuNoeud, errEnc := cle.PublicKey.Bytes()
	if errEnc != nil {
		t.Fatalf("la clé du nœud ne se chiffre pas : %v", errEnc)
	}
	if !bytes.Equal(brutsDuCert, brutsDuNoeud) {
		t.Error("le certificat ne porte pas la clé du nœud : il ne prouve rien")
	}
}

func TestCertificatRenduParLApiEtNonParLeSeulAppel(t *testing.T) {
	testHome(t)

	rec := httptest.NewRecorder()
	handleClusterNode(rec, httptest.NewRequest(http.MethodGet, "/api/cluster/node", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("la route rend %d, attendu 200", rec.Code)
	}

	var rendu map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &rendu); err != nil {
		t.Fatalf("la réponse n'est pas du JSON : %v", err)
	}
	cert, _ := rendu["certificat"].(string)
	if cert == "" {
		t.Fatalf("aucun certificat dans la réponse : %s", rec.Body.String())
	}
	if avis, _ := rendu["certificat_avis"].(string); avis != "" {
		t.Fatalf("le certificat est annoncé absent : %s", avis)
	}
	empreinte, _ := rendu["certificat_empreinte"].(string)
	if len(empreinte) != 64 {
		t.Errorf("l'empreinte rendue fait %d caractères : %q", len(empreinte), empreinte)
	}
	if expire, _ := rendu["certificat_expire_le"].(string); expire == "" {
		t.Error("la date d'expiration n'est pas rendue : le Hub ne peut pas la prévoir")
	}
	if bloc, _ := pem.Decode([]byte(cert)); bloc == nil {
		t.Error("le certificat rendu n'est pas un PEM")
	}

	brut := rec.Body.String()
	if strings.Contains(brut, "EC PRIVATE KEY") {
		t.Error("la clé privée a traversé la réponse de l'API")
	}
	if strings.Contains(brut, "cle_privee") {
		t.Error("« cle_privee » a traversé la réponse de l'API")
	}
}
