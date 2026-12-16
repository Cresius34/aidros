package aidros

type candidatAdl struct {
	index      int32
	vendeurAMD bool
	present    bool
	existe     bool
}

func choixDeLAdaptateurAMD(candidats []candidatAdl) (int32, bool) {
	repli := int32(-1)
	for _, c := range candidats {
		if !c.vendeurAMD || !c.existe {
			continue
		}
		if c.present {
			return c.index, true
		}
		if repli < 0 {
			repli = c.index
		}
	}
	return repli, repli >= 0
}
