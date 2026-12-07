// lfrouterctl sends an in-memory configuration to the local encrypted Mihomo
// configuration socket. It is a development tool until lfrouterd owns this
// responsibility.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"strings"

	"router-lfexp/internal/configcrypto"
)

func main() {
	socketPath := flag.String("socket", "", "path to the encrypted Mihomo Unix socket")
	secretPath := flag.String("secret-file", "", "path to the 32-byte configuration secret")
	flag.Parse()
	if *socketPath == "" || *secretPath == "" {
		fmt.Fprintln(os.Stderr, "--socket and --secret-file are required")
		os.Exit(2)
	}
	secret, err := os.ReadFile(*secretPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read secret: %v\n", err)
		os.Exit(1)
	}
	config, err := io.ReadAll(os.Stdin)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read configuration: %v\n", err)
		os.Exit(1)
	}
	payload, err := configcrypto.Encrypt([]byte(strings.TrimSpace(string(secret))), config)
	if err != nil {
		fmt.Fprintf(os.Stderr, "encrypt configuration: %v\n", err)
		os.Exit(1)
	}
	conn, err := net.Dial("unix", *socketPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "connect configuration socket: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = conn.Close() }()
	if _, err := fmt.Fprintln(conn, payload); err != nil {
		fmt.Fprintf(os.Stderr, "send configuration: %v\n", err)
		os.Exit(1)
	}
	response, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		fmt.Fprintf(os.Stderr, "read response: %v\n", err)
		os.Exit(1)
	}
	if strings.TrimSpace(response) != "OK" {
		fmt.Fprintf(os.Stderr, "core rejected configuration: %s", response)
		os.Exit(1)
	}
}
