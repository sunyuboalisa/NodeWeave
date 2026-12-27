package control

// Network identity is independent of the virtual IPv4 prefix.
type Admin struct {
	Kind       string
	Credential Ticket
}

const AdminKind = "netdock-admin-v1"

type Room struct {
	ID         int
	Name, Code string
	CIDR       string
	Owner      string `json:",omitempty"`
}
