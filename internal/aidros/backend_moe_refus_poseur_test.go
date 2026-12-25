package aidros

import (
	"strings"
	"testing"
)

// shaPipDuJournal est la valeur que le poseur de Julien a trouvée chez le fournisseur
// le 25/12 (data/moe/logs/installation.log, 21 776 o, 11:41:19) ; shaPipEpingle est
// celle que le manifeste posait à ce moment-là, mesurée le 4/12.
const (
	shaPipDuJournal   = "5e94c07a6edd97b0253953e677990add4f01a9ae5a56ee3ff00fbfa17156985f"
	shaPipEpingle     = "356e0d0de21cdc348c3394084d90939b85e4246c4d14c76aee6ca4f46646ea98"
	cheminPieceGardee = `C:\ProgramData\Aidros\data\moe\dl\strata-0.2.42\get-pip.py.part`
)

// queueDuJournalDuPoseur : la queue REELLE de la panne du 25/12, au caractère près
// telle que PowerShell l'a rendue (lignes 297-304 du journal).
//
// Le pliage de la colonne casse l'empreinte en deux, entre « …c4d14c76 » et
// « aee6ca4f… », et casse aussi le chemin (« C:\Progra » / « mData\Aidros\… »).
// Donc une reconstruction qui INSERERAIT un espace entre les lignes de suite rendrait
// une empreinte fausse — et un test qui ne demande que « le sha est présent en entier »
// rougirait pour la bonne raison. C'est la garde anti-vert-gratuit de ce filet.
var queueDuJournalDuPoseur = []string{
	`C:\ProgramData\Aidros\data\moe\dl\strata-0.2.42\get-pip.py.part`,
	`Au caractère C:\ProgramData\Aidros\data\moe\installer-r6.ps1:76 : 32`,
	`+ ... tem.sha256){throw ('SHA-256 incorrect : '+$item.name+' | attendu '+$i ...`,
	`+                 ~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~`,
	`    + CategoryInfo          : OperationStopped: (SHA-256 incorre...get-pip.py.part:String) [], RuntimeException`,
	// Le pliage tompe au 47e caractere de l'empreinte : 47 + 17 = 64.
	`    + FullyQualifiedErrorId : SHA-256 incorrect : get-pip.py | attendu ` + shaPipEpingle[:47],
	`   ` + shaPipEpingle[47:] + ` | recu ` + shaPipDuJournal + ` | piece gardee C:\Progra`,
	`   mData\Aidros\data\moe\dl\strata-0.2.42\get-pip.py.part`,
}

// TestLaCauseDuRefusDuPoseurSeLitDansSaSortie : le 25/12, Julien n'avait au tableau de
// bord que « installation MoE : exit status 1 ; voir data/moe/logs/installation.log ».
// La cause était écrite, deux lignes plus haut, dans la sortie que le Go reçoit déjà
// (io.MultiWriter) : elle doit paraître, entière et sans empreinte coupée.
func TestLaCauseDuRefusDuPoseurSeLitDansSaSortie(t *testing.T) {
	cause := causeDuRefusDuPoseur(queueDuJournalDuPoseur)
	if cause == "" {
		t.Fatal("aucune cause relue : la panne ressort muette, comme le 16/11 et le 4/12")
	}
	for _, attendu := range []string{
		"SHA-256 incorrect",
		"get-pip.py",
		"attendu " + shaPipEpingle,
		"recu " + shaPipDuJournal,
		"piece gardee " + cheminPieceGardee,
	} {
		if !strings.Contains(cause, attendu) {
			t.Errorf("la cause rendue ne porte pas %q\nrendu : %s", attendu, cause)
		}
	}
	// Le pliage a cassé l'empreinte ET le chemin : un assemblage avec espace les
	// rendrait cassés, et ce sont les deux choses que l'humain doit pouvoir copier.
	for _, artefact := range []string{"c76 aee6ca4f", "C:\\Progra mData", "Progra mData"} {
		if strings.Contains(cause, artefact) {
			t.Errorf("la cause rendue porte l'artefact d'assemblage %q : les lignes de suite "+
				"se lisent SANS espace intermédiaire\nrendu : %s", artefact, cause)
		}
	}
	// Le plastron PowerShell (CategoryInfo, la ligne de tildes) n'est pas la panne.
	for _, plastron := range []string{"CategoryInfo", "~~~", "RuntimeException"} {
		if strings.Contains(cause, plastron) {
			t.Errorf("la cause rendue avale le plastron PowerShell %q : la lecture doit s'arreter "+
				"a la ligne vide, au « + », aux tildes\nrendu : %s", plastron, cause)
		}
	}
}

// TestLaCauseResteVideQuandLePoseurNaPasRefuse : une installation qui monte des poids
// rend des milliers de lignes de progression et aucun enregistrement d'erreur. Ne rien
// inventer : sans refus, la chaine est vide et le texte de panne reste celui d'avant.
func TestLaCauseResteVideQuandLePoseurNaPasRefuse(t *testing.T) {
	bruit := []string{
		"=== Step 5: downloading Mistral 5 Nano NemoChonk-Nano-95B-A7B Ultra ===",
		"  NemoChonk-Nano-95B-A7B-Ultra.strata:  42.85 / 50.70 GB (84%)",
		"  NemoChonk-Nano-95B-A7B-Ultra.strata:  50.70 / 50.70 GB (100%)",
		"  [ok] model file: C:\\ProgramData\\Aidros\\data\\moe\\data\\models\\nemochonk\\NemoChonk-Nano-95B-A7B-Ultra.strata",
	}
	if cause := causeDuRefusDuPoseur(bruit); cause != "" {
		t.Errorf("cause rendue sur une sortie sans refus : %q", cause)
	}
	if cause := causeDuRefusDuPoseur(nil); cause != "" {
		t.Errorf("cause rendue sur une sortie vide : %q", cause)
	}
}

// TestLaQueueGardeSaBorneEtLeRefusDuBout : le poseur depasse 50 Go de poids et ecrit des
// milliers de lignes. La queue est bornee, et le refus — qui arrive a la fin — doit
// survire. La sortie est ici decoupee en morceaux de sept octets, comme elle arrive
// reellement par fragments : une ligne peut etre cassee en deux par un decoupage, et
// l'empreinte doit sortir entiere quand meme.
func TestLaQueueGardeSaBorneEtLeRefusDuBout(t *testing.T) {
	q := &queueDeRefus{}
	var brut strings.Builder
	for i := 0; i < 500; i++ {
		brut.WriteString("  NemoChonk-Nano-95B-A7B-Ultra.strata:   1.82 / 50.70 GB (3%)\n")
	}
	for _, l := range queueDuJournalDuPoseur {
		brut.WriteString(l + "\n")
	}
	octets := []byte(brut.String())
	for i := 0; i < len(octets); i += 7 {
		fin := i + 7
		if fin > len(octets) {
			fin = len(octets)
		}
		n, err := q.Write(octets[i:fin])
		if err != nil || n != fin-i {
			t.Fatalf("Write a rendu %d, %v sur un morceau de %d octets", n, err, fin-i)
		}
	}
	q.mu.Lock()
	garde := len(q.lignes)
	q.mu.Unlock()
	if garde != queueDeRefusBorn {
		t.Errorf("la queue garde %d lignes, la borne est %d : la memoire n'est pas bornee", garde, queueDeRefusBorn)
	}
	cause := q.cause()
	if !strings.Contains(cause, "recu "+shaPipDuJournal) {
		t.Errorf("le refus du bout de la sortie n'est plus nomme (queue bornee a %d lignes)\nrendu : %s",
			queueDeRefusBorn, cause)
	}
}

// TestLaCauseSarreteAuPlastronPowerShell : PowerShell habille chaque refus d'un plastron
// (CategoryInfo, PSMessageDetails). La cause est le MESSAGE, et le message du DERNIER
// enregistrement — celui qui a tué le poseur — pas le premier venu.
func TestLaCauseSarreteAuPlastronPowerShell(t *testing.T) {
	lignes := []string{
		`    + FullyQualifiedErrorId : premier refus`,
		`    + CategoryInfo          : NotSpecified: (:) [], RuntimeException`,
		`    + FullyQualifiedErrorId : refus : la piece est absente`,
		`    + CategoryInfo          : OperationStopped: (:) [], RuntimeException`,
		`    + PSMessageDetails      : Suite du dossier, pas la panne`,
	}
	if cause := causeDuRefusDuPoseur(lignes); cause != "refus : la piece est absente" {
		t.Errorf("la cause doit etre le message du dernier refus, et s'arreter a la ligne « + » : rendu %q", cause)
	}
}

// TestLaCauseSeBorneEnLongueur : le message du poseur porte un chemin de garde complet ;
// le tableau de bord n'est pas un journal. La cause est tronquee, pas coupee en plein
// milieu d'une phrase de 4 000 caracteres.
func TestLaCauseSeBorneEnLongueur(t *testing.T) {
	lignes := []string{"    + FullyQualifiedErrorId : refus : " + strings.Repeat("a", 900)}
	cause := causeDuRefusDuPoseur(lignes)
	if r := []rune(cause); len(r) > longueurCauseDuRefus+1 {
		t.Errorf("la cause rendue fait %d caracteres, la borne est %d", len(r), longueurCauseDuRefus)
	}
	if !strings.HasSuffix(cause, "…") {
		t.Errorf("une cause tronquee doit le dire, rendu : %s…", cause[:40])
	}
}
