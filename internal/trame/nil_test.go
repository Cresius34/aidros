package trame

import "testing"

func TestTisserRefuseUneTrameNilSansPaniquer(t *testing.T) {
	x := Tisser(nil, nil, optsTest())
	if x == nil {
		t.Fatal("Tisser doit rendre une execution, pas un nil")
	}
	if x.Etat != Echouee {
		t.Fatalf("une trame nil doit echouer, la passe rend %s", x.Etat)
	}
	if x.Erreur == nil || x.Erreur.Code != codeTrameIlleisible {
		t.Fatalf("le refus doit nommer codeTrameIlleisible, il rend %+v", x.Erreur)
	}
	if x.Erreur.Champ != "trame" || !x.Erreur.Remediable {
		t.Errorf("le refus nil doit porter le champ trame et rester repareable, il rend %+v", x.Erreur)
	}
	if x.DebutLe == "" || x.FinLe == "" {
		t.Error("une execution refusee doit porter ses deux horodatages")
	}
	if len(x.Etapes) != 0 {
		t.Errorf("aucun noeud ne doit etre joue pour une trame nil, le journal rend %d etapes", len(x.Etapes))
	}
}
