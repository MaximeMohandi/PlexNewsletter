package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
)

// dropPrivileges fait tourner le serveur sous PUID:PGID quand il démarre en root.
// Le dossier de données, créé par Docker en root, est remis à cet utilisateur
// avec ses fichiers directs. Hors root, ne fait rien.
func dropPrivileges(dataDir string) error {
	if os.Geteuid() != 0 {
		return nil
	}
	uid, err := idFromEnv("PUID")
	if err != nil {
		return err
	}
	gid, err := idFromEnv("PGID")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dataDir, 0o750); err != nil {
		return fmt.Errorf("création de %s : %w", dataDir, err)
	}
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		return fmt.Errorf("lecture de %s : %w", dataDir, err)
	}
	if err := os.Lchown(dataDir, uid, gid); err != nil {
		return fmt.Errorf("propriété de %s : %w", dataDir, err)
	}
	for _, e := range entries {
		p := dataDir + string(os.PathSeparator) + e.Name()
		if err := os.Lchown(p, uid, gid); err != nil {
			return fmt.Errorf("propriété de %s : %w", p, err)
		}
	}
	if err := syscall.Setgroups([]int{gid}); err != nil {
		return fmt.Errorf("setgroups : %w", err)
	}
	if err := syscall.Setgid(gid); err != nil {
		return fmt.Errorf("setgid : %w", err)
	}
	if err := syscall.Setuid(uid); err != nil {
		return fmt.Errorf("setuid : %w", err)
	}
	return nil
}

func idFromEnv(key string) (int, error) {
	raw := strings.TrimSpace(env(key, "1000"))
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s doit être un entier strictement positif, reçu %q", key, raw)
	}
	return n, nil
}
