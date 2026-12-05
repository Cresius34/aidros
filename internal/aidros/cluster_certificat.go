package aidros

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"math/big"
	"strings"
	"time"
)

const (
	clePriveeNoeud       = "cle_privee"
	certificatNoeud      = "certificat"
	dureeCertificat      = 398 * 24 * time.Hour
	toleranceHorloge     = time.Hour
	algorithmeCertificat = "ECDSA-P256"
)

func clePriveeDuNoeud() (*ecdsa.PrivateKey, *ClusterErreur) {
	if brut := getBytes(bkCluster, clePriveeNoeud); len(brut) > 0 {
		cle, e := decodeClePrivee(brut)
		if e != nil {
			return nil, e
		}
		reecrit, err := encodeClePrivee(cle)
		if err != nil {
			return nil, &ClusterErreur{Code: "cle_privee_non_reencodable", Message: "la clé privée relue ne se réécrit pas à l'identique", Recu: err.Error(), Attendu: "un bloc PEM réversible", Champ: clePriveeNoeud, Remediable: true}
		}
		if string(reecrit) != string(brut) {
			return cle, &ClusterErreur{Code: "cle_privee_non_fidele", Message: "la clé privée ne se relit pas telle qu'elle a été écrite : la redéposer", Recu: fmt.Sprintf("%d octets relus", len(reecrit)), Attendu: fmt.Sprintf("%d octets écrits", len(brut)), Champ: clePriveeNoeud, Remediable: true}
		}
		return cle, nil
	}

	cle, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, &ClusterErreur{Code: "cle_privee_non_generee", Message: "le générateur de clés n'a rien rendu", Recu: err.Error(), Attendu: "une clé ECDSA P-256", Champ: clePriveeNoeud, Remediable: true}
	}
	brut, err := encodeClePrivee(cle)
	if err != nil {
		return nil, &ClusterErreur{Code: "cle_privee_non_encodee", Message: "la clé neuve n'a pas pu être encodée", Recu: err.Error(), Attendu: "un bloc PEM", Champ: clePriveeNoeud, Remediable: true}
	}
	if err := putBytes(bkCluster, clePriveeNoeud, brut); err != nil {
		return nil, &ClusterErreur{Code: "cle_privee_non_enregistree", Message: "la clé privée n'a pas pu être écrite sur ce disque", Recu: err.Error(), Attendu: "un magasin inscriptible", Champ: clePriveeNoeud, Remediable: true}
	}
	var e *ClusterErreur
	cle, e = decodeClePrivee(getBytes(bkCluster, clePriveeNoeud))
	if e != nil {
		return nil, e
	}
	return cle, nil
}

func encodeClePrivee(cle *ecdsa.PrivateKey) ([]byte, error) {
	brut, err := x509.MarshalECPrivateKey(cle)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: brut}), nil
}

func decodeClePrivee(brut []byte) (*ecdsa.PrivateKey, *ClusterErreur) {
	bloc, _ := pem.Decode(brut)
	if bloc == nil {
		return nil, &ClusterErreur{Code: "cle_privee_illisible", Message: "la clé privée est illisible sur ce disque", Recu: fmt.Sprintf("%d octets", len(brut)), Attendu: "un bloc PEM « EC PRIVATE KEY »", Champ: clePriveeNoeud, Remediable: true}
	}
	cle, err := x509.ParseECPrivateKey(bloc.Bytes)
	if err != nil {
		return nil, &ClusterErreur{Code: "cle_privee_non_parsers", Message: "le bloc PEM relue n'est pas une clé EC", Recu: err.Error(), Attendu: algorithmeCertificat, Champ: clePriveeNoeud, Remediable: true}
	}
	return cle, nil
}

func certificatDuNoeud(nodeID string) (string, string, *ClusterErreur) {
	if nodeID = strings.TrimSpace(nodeID); nodeID == "" {
		return "", "", &ClusterErreur{Code: "node_id_manquant", Message: "aucun certificat sans identifiant de nœud", Recu: "(vide)", Attendu: "un node_id non vide", Champ: "node_id", Remediable: true}
	}
	if brut := getStr(bkCluster, certificatNoeud); brut != "" {
		pemCert, empreinte, e := relitCertificat(brut, nodeID)
		if e == nil {
			return pemCert, empreinte, nil
		}
		if e.Code != "certificat_hors_service" {
			return "", "", e
		}
	}

	cle, e := clePriveeDuNoeud()
	if e != nil {
		return "", "", e
	}
	maintenant := time.Now().UTC()
	numero, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return "", "", &ClusterErreur{Code: "numero_de_serie_impossible", Message: "le générateur n'a rendu aucun numéro de série", Recu: err.Error(), Attendu: "un entier de 128 bits", Champ: "numero_de_serie", Remediable: true}
	}
	gabarit := x509.Certificate{
		SerialNumber:          numero,
		Subject:               pkix.Name{CommonName: nodeID, Organization: []string{"Aidros"}},
		NotBefore:             maintenant.Add(-toleranceHorloge),
		NotAfter:              maintenant.Add(dureeCertificat),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, &gabarit, &gabarit, &cle.PublicKey, cle)
	if e := err; e != nil {
		return "", "", &ClusterErreur{Code: "certificat_non_delivre", Message: "le certificat n'a pas pu être signé", Recu: e.Error(), Attendu: algorithmeCertificat, Champ: certificatNoeud, Remediable: true}
	}
	brut := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	if err := putStr(bkCluster, certificatNoeud, brut); err != nil {
		return "", "", &ClusterErreur{Code: "certificat_non_enregistre", Message: "le certificat n'a pas pu être écrit sur ce disque", Recu: err.Error(), Attendu: "un magasin inscriptible", Champ: certificatNoeud, Remediable: true}
	}
	pemCert, empreinte, e := relitCertificat(getStr(bkCluster, certificatNoeud), nodeID)
	if e != nil {
		return "", "", e
	}
	return pemCert, empreinte, nil
}

func relitCertificat(brut, nodeID string) (string, string, *ClusterErreur) {
	bloc, _ := pem.Decode([]byte(brut))
	if bloc == nil || bloc.Type != "CERTIFICATE" {
		return "", "", &ClusterErreur{Code: "certificat_illisible", Message: "le certificat est illisible sur ce disque", Recu: fmt.Sprintf("%d octets", len(brut)), Attendu: "un bloc PEM « CERTIFICATE »", Champ: certificatNoeud, Remediable: true}
	}
	cert, err := x509.ParseCertificate(bloc.Bytes)
	if err != nil {
		return "", "", &ClusterErreur{Code: "certificat_non_parse", Message: "le bloc relue n'est pas un certificat", Recu: err.Error(), Attendu: "un certificat X.509", Champ: certificatNoeud, Remediable: true}
	}
	if cert.Subject.CommonName != nodeID {
		return "", "", &ClusterErreur{Code: "certificat_d_un_autre_noeud", Message: "le certificat sur ce disque ne porte pas cet identifiant", Recu: cert.Subject.CommonName, Attendu: nodeID, Champ: "node_id", Remediable: true}
	}
	maintenant := time.Now().UTC()
	if maintenant.After(cert.NotAfter) {
		return "", "", &ClusterErreur{Code: "certificat_hors_service", Message: "le certificat a expiré, il sera redélivré", Recu: cert.NotAfter.Format(time.RFC3339), Attendu: "une date au plus tard aujourd'hui", Champ: "expire_le", Remediable: true}
	}
	somme := sha256.Sum256(bloc.Bytes)
	return brut, hex.EncodeToString(somme[:]), nil
}

func certificatExpireLe(pemCert string) string {
	bloc, _ := pem.Decode([]byte(pemCert))
	if bloc == nil {
		return ""
	}
	cert, err := x509.ParseCertificate(bloc.Bytes)
	if err != nil {
		return ""
	}
	return cert.NotAfter.UTC().Format(time.RFC3339)
}

func clePriveePresente() bool {
	return len(getBytes(bkCluster, clePriveeNoeud)) > 0
}
