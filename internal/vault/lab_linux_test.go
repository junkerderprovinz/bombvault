package vault

import "os"

func elevated() bool { return os.Geteuid() == 0 }
