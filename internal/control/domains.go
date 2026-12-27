package control

type DNSChange struct {
	ID                        int
	Code, IP, Label, Previous string
}
