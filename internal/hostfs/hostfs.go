// Package hostfs converts between the paths BombVault works with and those of
// the operating system it runs on. Inside the program an absolute path is a
// POSIX path, and on Windows its first element is the drive, as in /C/Users/x,
// the form restic records the paths of a Windows backup in.
package hostfs
