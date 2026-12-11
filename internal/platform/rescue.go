package platform

// Rescue implements Platform for BombVault Rescue, the stick a computer
// starts from to get its disks back. It lays out its files like a desktop.
type Rescue struct{ Desktop }

var _ Platform = Rescue{}

func (Rescue) Kind() Kind { return KindRescue }
