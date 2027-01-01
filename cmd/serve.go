package cmd

import (
	"fmt"
	"net"
	"os"
	"strings"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/migration"
	"github.com/ananthakumaran/paisa/internal/server"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	log "github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

var port int
var host string
var insecureNoAuth bool

func isLoopbackHost(h string) bool {
	trimmed := strings.TrimSpace(h)
	if trimmed == "" {
		return false
	}
	if strings.EqualFold(trimmed, "localhost") {
		return true
	}
	ip := net.ParseIP(trimmed)
	return ip != nil && ip.IsLoopback()
}

func validateServeSecurity(h string, allowInsecure bool, cfg config.Config) error {
	if isLoopbackHost(h) {
		return nil
	}
	if len(cfg.UserAccounts) > 0 || config.GetEffectiveOIDC().Enabled {
		return nil
	}
	if allowInsecure || strings.EqualFold(os.Getenv("PAISA_INSECURE_NO_AUTH"), "true") {
		log.Warnf("Starting server on non-loopback host %q without authentication (--insecure-no-auth / PAISA_INSECURE_NO_AUTH)", h)
		return nil
	}
	return fmt.Errorf("refusing to listen on non-loopback address %q without authentication configured; configure user_accounts or oidc, or pass --insecure-no-auth / PAISA_INSECURE_NO_AUTH=true", h)
}

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "serve the WEB UI",
	Run: func(cmd *cobra.Command, args []string) {
		if err := validateServeSecurity(host, insecureNoAuth, config.GetConfig()); err != nil {
			log.Fatal(err)
		}

		db, err := utils.OpenDB()
		if err != nil {
			log.Fatal(err)
		}

		if err := migration.RunMigrations(db); err != nil {
			log.Fatal(err)
		}

		if os.Getenv("PAISA_DEBUG") == "true" {
			db = db.Debug()
		}

		service.WarmCache(db)
		server.Listen(db, host, port)
	},
}

func init() {
	rootCmd.AddCommand(serveCmd)
	serveCmd.Flags().IntVarP(&port, "port", "p", 7500, "port to listen on")
	serveCmd.Flags().StringVar(&host, "host", "127.0.0.1", "host to listen on (use 0.0.0.0 for all interfaces)")
	serveCmd.Flags().BoolVar(&insecureNoAuth, "insecure-no-auth", false, "allow listening on a non-loopback address without authentication")
}
