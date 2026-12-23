package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tethrtv/tethr/internal/api"
	"github.com/tethrtv/tethr/internal/calendar"
	"github.com/tethrtv/tethr/internal/core"
	"github.com/tethrtv/tethr/internal/healthcheck"
	"github.com/tethrtv/tethr/internal/hooks"
	"github.com/tethrtv/tethr/internal/jobs"
	"github.com/tethrtv/tethr/internal/limit"
	"github.com/tethrtv/tethr/internal/mail"
	"github.com/tethrtv/tethr/internal/mdblist"
	"github.com/tethrtv/tethr/internal/meta"
	"github.com/tethrtv/tethr/internal/tmdb"
	"github.com/tethrtv/tethr/internal/traktcompat"
	"github.com/tethrtv/tethr/internal/tvmaze"
	"github.com/tethrtv/tethr/internal/wikidata"
	"github.com/tethrtv/tethr/migrations"
)

const localDatabase = "postgres://tethr:tethr@localhost:5432/tethr?sslmode=disable"

var version = "dev"

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	run := serve
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "migrate":
			run = migrate
		case "invite":
			run = invite
		case "app":
			run = app
		case "apps":
			run = apps
		case "report":
			run = report
		case "review":
			run = review
		case "official":
			run = official
		case "seed":
			run = seed
		}
	}
	if err := run(log); err != nil {
		log.Error("tethr stopped", "err", err)
		os.Exit(1)
	}
}

func migrate(log *slog.Logger) error {
	results, err := migrations.Up(context.Background(), envOr("DATABASE_URL", localDatabase))
	if err != nil {
		return err
	}
	for _, r := range results {
		log.Info("migrated", "version", r.Source.Version, "file", r.Source.Path)
	}
	log.Info("database is up to date")
	return nil
}

func review(*slog.Logger) error {
	usage := errors.New("usage: tethr review [batch <batch> | accept <id or batch> | dismiss <id or batch> <reason>]")
	ctx := context.Background()
	db, err := connect(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	args := os.Args[2:]
	if len(args) == 0 || args[0] == "batch" {
		entries, err := core.OpenReview(ctx, db)
		if err != nil {
			return err
		}
		if len(args) > 1 {
			entries = slices.DeleteFunc(entries, func(e core.ReviewEntry) bool { return e.Batch != args[1] })
		}
		printReview(entries, len(args) == 0)
		return nil
	}
	if len(args) < 2 {
		return usage
	}
	switch {
	case args[0] == "accept":
		n, err := core.AcceptReview(ctx, db, args[1])
		if err != nil {
			return err
		}
		fmt.Printf("Accepted %d %s.\n", n, plural(n, "entry", "entries"))
	case args[0] == "dismiss" && len(args) > 2:
		n, err := core.DismissReview(ctx, db, args[1], strings.Join(args[2:], " "))
		if err != nil {
			return err
		}
		fmt.Printf("Dismissed %d %s.\n", n, plural(n, "entry", "entries"))
	default:
		return usage
	}
	return nil
}

func printReview(entries []core.ReviewEntry, collapse bool) {
	if len(entries) == 0 {
		fmt.Println("Nothing to review.")
		return
	}
	batches := map[[2]string][]core.ReviewEntry{}
	for _, e := range entries {
		if e.Batch != "" {
			k := [2]string{e.Kind, e.Batch}
			batches[k] = append(batches[k], e)
		}
	}
	kind := ""
	for i, e := range entries {
		if e.Kind != kind {
			kind = e.Kind
			n := 0
			for _, o := range entries {
				if o.Kind == kind {
					n++
				}
			}
			fmt.Printf("\n%s\n", core.ReviewCount(kind, n))
		}
		if collapse && e.Batch != "" {
			k := [2]string{e.Kind, e.Batch}
			if b, ok := batches[k]; ok {
				fmt.Printf("  %s: %s  %s\n", e.Batch, core.BatchSummary(e.Kind, b), wikidata.BatchURL(e.Batch))
				delete(batches, k)
			}
			continue
		}
		if e.Kind == core.ReportedTitle {
			if i == 0 || !core.SameReport(entries[i-1], e) {
				last := i
				for last+1 < len(entries) && core.SameReport(entries[last+1], e) {
					last++
				}
				fmt.Printf("  %d  %s  %s\n", entries[last].ID, e.Describe(), core.WikidataURL(e.QID))
			}
			fmt.Printf("        %s\n", e.Said())
			continue
		}
		fmt.Printf("  %d  %s  %s\n", e.ID, e.Describe(), core.WikidataURL(e.QID))
	}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func seed(log *slog.Logger) error {
	flags := flag.NewFlagSet("seed", flag.ContinueOnError)
	classes := flags.String("classes", "", "comma-separated gzipped class files")
	labels := flags.String("labels", "", "gzipped labels for items with no English or mul label")
	names := flags.String("names", "", "names a week before the snapshot, for items edited that week")
	taken := flags.String("taken", "", "when the snapshot was taken, RFC 3339")
	if err := flags.Parse(os.Args[2:]); err != nil {
		return err
	}
	at, err := time.Parse(time.RFC3339, *taken)
	if err != nil || flags.NArg() == 0 {
		return errors.New("usage: tethr seed -taken <time> [-classes a.gz,b.gz] [-labels l.gz] [-names n.jsonl] <items.gz> [more.gz]")
	}
	ctx := context.Background()
	db, err := connect(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	s := jobs.Seed{DB: db, Log: log, Items: flags.Args(), Labels: *labels, Names: *names, Taken: at}
	if *classes != "" {
		s.Classes = strings.Split(*classes, ",")
	}
	return s.Run(ctx)
}

func invite(*slog.Logger) error {
	ctx := context.Background()
	db, err := connect(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	args := os.Args[2:]
	switch {
	case len(args) == 1 && (args[0] == "pause" || args[0] == "resume"):
		if err := core.PauseInvites(ctx, db, args[0] == "pause"); err != nil {
			return err
		}
		fmt.Printf("Invites %sd. Codes already made still work.\n", args[0])
		return nil
	case len(args) > 0 && args[0] == "grant":
		n, err := strconv.Atoi(strings.Join(args[2:], ""))
		if len(args) != 3 || err != nil || n < 1 {
			return errors.New("usage: tethr invite grant <username> <how many>")
		}
		left, err := core.GrantInvites(ctx, db, args[1], n)
		if err != nil {
			return err
		}
		fmt.Printf("%s can make %d more invites.\n", args[1], left)
		return nil
	}
	code, err := core.CreateInvite(ctx, db, strings.Join(args, " "))
	if err != nil {
		return err
	}
	fmt.Printf("%s\n%s/join?invite=%s\n", code, envOr("APP_URL", "http://localhost:5173"), code)
	return nil
}

func app(*slog.Logger) error {
	if len(os.Args) < 3 {
		return errors.New("usage: tethr app <name> [redirect-uri...]")
	}
	ctx := context.Background()
	db, err := connect(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	a, err := core.CreateApp(ctx, db, os.Args[2], os.Args[3:])
	if err != nil {
		return err
	}
	fmt.Printf("client id:     %s\nclient secret: %s\n", a.ClientID, a.ClientSecret)
	return nil
}

func apps(*slog.Logger) error {
	usage := errors.New("usage: tethr apps [suspend <client-id> <reason> | restore <client-id>]")
	ctx := context.Background()
	db, err := connect(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	args := os.Args[2:]
	switch {
	case len(args) == 0:
		all, err := core.AllApps(ctx, db)
		if err != nil {
			return err
		}
		if len(all) == 0 {
			fmt.Println("No apps registered.")
		}
		for _, a := range all {
			owner := "made on the server"
			if a.OwnerEmail != nil {
				owner = "by " + *a.OwnerEmail
			}
			n := int(a.Connections)
			terms := "no terms recorded"
			if a.TermsVersion != nil {
				terms = "terms of " + *a.TermsVersion
			}
			fmt.Printf("%s  %q %s, %d %s, since %s, %s\n", a.ClientID, a.Name, owner, n, plural(n, "connection", "connections"), a.CreatedAt.Format("2 Jan 2006"), terms)
			if a.SuspendedAt != nil {
				fmt.Printf("    suspended on %s: %s\n", a.SuspendedAt.Format("2 Jan 2006"), *a.SuspendedReason)
			}
		}
	case len(args) > 2 && args[0] == "suspend":
		reason := strings.Join(args[2:], " ")
		a, err := core.SuspendApp(ctx, db, args[1], reason)
		if err != nil {
			return err
		}
		fmt.Printf("Suspended %s. It can't sign anyone in or use its tokens until it's restored.\n", a.Name)
		return emailAppOwner(ctx, a, func(to string) (mail.Message, error) {
			return api.SuspendedAppEmail(envOr("APP_URL", "http://localhost:5173"), to, a.Name, reason)
		})
	case len(args) == 2 && args[0] == "restore":
		a, err := core.RestoreApp(ctx, db, args[1])
		if err != nil {
			return err
		}
		fmt.Printf("Restored %s.\n", a.Name)
		return emailAppOwner(ctx, a, func(to string) (mail.Message, error) {
			return api.RestoredAppEmail(envOr("APP_URL", "http://localhost:5173"), to, a.Name)
		})
	default:
		return usage
	}
	return nil
}

func emailAppOwner(ctx context.Context, a core.ChangedApp, build func(to string) (mail.Message, error)) error {
	if a.Email == nil {
		fmt.Println("It was made on the server, so there's nobody to email.")
		return nil
	}
	m, err := build(*a.Email)
	if err != nil {
		return fmt.Errorf("couldn't write the email to %s, so tell them yourself: %w", *a.Email, err)
	}
	if err := mailer().Send(ctx, m); err != nil {
		return fmt.Errorf("couldn't email %s, so tell them yourself: %w", *a.Email, err)
	}
	fmt.Printf("Emailed %s.\n", *a.Email)
	return nil
}

func official(*slog.Logger) error {
	if len(os.Args) != 3 {
		return errors.New("usage: tethr official <email>")
	}
	ctx := context.Background()
	db, err := connect(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	if _, err := core.CreateOfficialAccount(ctx, db, os.Args[2]); err != nil {
		return err
	}
	fmt.Printf("Made @%s for %s. Sign in with that email to make Tethr's lists.\n", core.OfficialUsername, os.Args[2])
	return nil
}

func report(*slog.Logger) error {
	usage := errors.New("usage: tethr report [keep <list-id> | remove <list-id> <reason the owner will read>]")
	ctx := context.Background()
	db, err := connect(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	args := os.Args[2:]
	if len(args) == 0 {
		reports, err := core.OpenReports(ctx, db)
		if err != nil {
			return err
		}
		if len(reports) == 0 {
			fmt.Println("No reports waiting.")
		}
		for _, r := range reports {
			from := "a deleted profile"
			if r.ReporterUsername != nil {
				from = *r.ReporterUsername
			}
			where := ""
			if r.Hidden {
				where = ", out of browsing"
			}
			fmt.Printf("%d  %q by %s%s: %s, from %s on %s\n", r.ListID, r.ListName, r.OwnerUsername, where, r.Reason, from, r.CreatedAt.Format("2 Jan 15:04"))
			if r.Note != nil {
				fmt.Printf("    %s\n", *r.Note)
			}
		}
		return nil
	}
	if len(args) < 2 {
		return usage
	}
	id, err := strconv.ParseInt(args[1], 10, 64)
	if err != nil {
		return usage
	}
	switch {
	case args[0] == "keep":
		if err := core.KeepList(ctx, db, id); err != nil {
			return err
		}
		fmt.Printf("Kept %d. It's back in browsing.\n", id)
	case args[0] == "remove" && len(args) > 2:
		removed, err := core.RemoveList(ctx, db, id)
		if err != nil {
			return err
		}
		m, err := api.RemovedListEmail(envOr("APP_URL", "http://localhost:5173"), removed, strings.Join(args[2:], " "))
		if err != nil {
			return err
		}
		if err := mailer().Send(ctx, m); err != nil {
			return fmt.Errorf("made %d private, but couldn't email its owner at %s: %w", id, removed.Email, err)
		}
		fmt.Printf("Made %d private and emailed %s.\n", id, removed.Email)
	default:
		return usage
	}
	return nil
}

func mailer() mail.SMTP {
	return mail.SMTP{
		Addr:     envOr("SMTP_ADDR", "localhost:1025"),
		Username: os.Getenv("SMTP_USERNAME"),
		Password: os.Getenv("SMTP_PASSWORD"),
		From:     envOr("MAIL_FROM", "Tethr <sign-in@mail.tethr.tv>"),
	}
}

func serve(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := connect(ctx)
	if err != nil {
		return err
	}
	defer db.Close()

	appURL := envOr("APP_URL", "http://localhost:5173")
	london, err := time.LoadLocation("Europe/London")
	if err != nil {
		return err
	}
	origins := strings.Split(envOr("ALLOWED_ORIGINS", appURL), ",")
	wa, err := webauthn.New(&webauthn.Config{
		RPID:          envOr("WEBAUTHN_RP_ID", "localhost"),
		RPDisplayName: "Tethr",
		RPOrigins:     origins,
	})
	if err != nil {
		return err
	}
	signUps, err := signUpRules()
	if err != nil {
		return err
	}
	limits := limit.Standard(os.Getenv("CLIENT_IP_HEADER"))
	apiURL := envOr("API_URL", "http://localhost:8080")
	v1 := &api.Server{
		DB:             db,
		WebAuthn:       wa,
		SignUps:        signUps,
		Log:            log,
		AppURL:         appURL,
		APIURL:         apiURL,
		AllowedOrigins: origins,
		Limits:         limits,
		Version:        version,
		Cookie: api.CookieConfig{
			Name:   envOr("SESSION_COOKIE", "tethr_session"),
			Domain: os.Getenv("COOKIE_DOMAIN"),
			Secure: strings.HasPrefix(appURL, "https://"),
		},
		ReportsTo: envOr("REPORTS_EMAIL", "reports@tethr.tv"),
		Mail:      mailer(),
		MDBList:   (&mdblist.Client{}).Fetch,
	}

	ping := &healthcheck.Pinger{Key: os.Getenv("HEALTHCHECKS_PING_KEY"), Log: log}
	if ping.Key == "" && strings.HasPrefix(appURL, "https://") {
		log.Warn("HEALTHCHECKS_PING_KEY isn't set, so nobody hears when a background job stops working")
	}
	go jobs.Imports{DB: db, Log: log, Ping: ping}.Run(ctx)
	go jobs.Cleanup{DB: db, Log: log, Ping: ping}.Run(ctx)
	go jobs.Reports{DB: db, Mail: v1.Mail, To: v1.ReportsTo, AppURL: appURL, Zone: london, Log: log, Ping: ping}.Run(ctx)
	wd := &wikidata.Client{UserAgent: "Tethr/" + version + " (https://github.com/tethrtv/tethr)"}
	go jobs.Titles{DB: db, Wikidata: wd, Log: log, Ping: ping}.Run(ctx)
	go jobs.Sweep{DB: db, Wikidata: wd, Log: log, Ping: ping}.Run(ctx)
	go jobs.Feed{DB: db, Wikidata: wd, Log: log, Ping: ping}.Run(ctx)
	go jobs.TVmaze{DB: db, TVmaze: &tvmaze.Client{UserAgent: wd.UserAgent, Gap: 600 * time.Millisecond}, Log: log, Ping: ping}.Run(ctx)
	media := &hooks.Server{DB: db, Log: log}
	var details *meta.Server
	var client *tmdb.Client
	if token := os.Getenv("TMDB_TOKEN"); token != "" {
		client = &tmdb.Client{Token: token}
		outlines := jobs.Outlines{DB: db, TMDB: client, Log: log, Ping: ping}
		go outlines.Run(ctx)
		v1.FetchOrder = outlines.Order
		media.TMDB = client
		details = &meta.Server{TMDB: client, Log: log, SignedIn: v1.SignedIn, IPHeader: os.Getenv("CLIENT_IP_HEADER")}
	} else {
		log.Warn("TMDB_TOKEN isn't set, so Up next won't fill in, the website shows no names or posters, and media servers can't log episodes of shows Tethr hasn't seen yet")
	}
	if os.Getenv("API_URL") == "" && strings.HasPrefix(appURL, "https://") {
		log.Warn("API_URL isn't set, so one-click unsubscribe in the weekly email points at localhost")
	}
	go jobs.Weekly{DB: db, Mail: v1.Mail, TMDB: client, AppURL: appURL, APIURL: apiURL, Zone: london, Log: log, Ping: ping}.Run(ctx)

	addr := ":" + envOr("PORT", "8080")
	srv := &http.Server{
		Addr: addr,
		Handler: routes(v1.Handler(), &traktcompat.Server{DB: db, AppURL: appURL, Log: log, Limits: limits}, media, &calendar.Server{DB: db, AppURL: appURL, Log: log}, details, func(ctx context.Context) error {
			err := db.Ping(ctx)
			if err != nil {
				log.Warn("health check couldn't reach the database", "err", err)
			}
			return err
		}),
		ReadHeaderTimeout: 5 * time.Second,
	}

	errs := make(chan error, 1)
	go func() { errs <- srv.ListenAndServe() }()
	log.Info("listening", "addr", addr, "version", version)

	select {
	case err := <-errs:
		return err
	case <-ctx.Done():
	}

	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil {
		return err
	}
	if err := <-errs; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func routes(v1 http.Handler, trakt *traktcompat.Server, media *hooks.Server, cal *calendar.Server, details *meta.Server, ready func(context.Context) error) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/v1/", v1)
	trakt.Routes(mux)
	media.Routes(mux)
	cal.Routes(mux)
	if details != nil {
		details.Routes(mux)
	}
	api.Docs(mux)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"name": "tethr", "version": version})
	})
	health := remembered(ready, 5*time.Second)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if err := health(ctx); err != nil {
			http.Error(w, "the database isn't answering", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	return mux
}

func connect(ctx context.Context) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(envOr("DATABASE_URL", localDatabase))
	if err != nil {
		return nil, err
	}
	// JIT compiling adds hundreds of milliseconds to catalogue-wide queries and never pays off for queries this short.
	cfg.ConnConfig.RuntimeParams["jit"] = "off"
	return pgxpool.NewWithConfig(ctx, cfg)
}

func signUpRules() (core.SignUpRules, error) {
	rules := core.SignUpRules{InviteOnly: os.Getenv("SIGNUPS") == "invite"}
	if v := os.Getenv("SIGNUPS_PER_DAY"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > math.MaxInt32 {
			return rules, errors.New("SIGNUPS_PER_DAY must be a whole number above zero")
		}
		rules.PerDay = n
	}
	return rules, nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func remembered(check func(context.Context) error, keep time.Duration) func(context.Context) error {
	var mu sync.Mutex
	var at time.Time
	var last error
	return func(ctx context.Context) error {
		mu.Lock()
		defer mu.Unlock()
		if !at.IsZero() && time.Since(at) < keep {
			return last
		}
		last, at = check(ctx), time.Now()
		return last
	}
}
