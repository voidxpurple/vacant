package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"
)

const (
	MessageDMJobAlert         = "dm.job_alert"
	defaultDMRateLimitBackoff = time.Second
)

var (
	ErrDMBlocked     = errors.New("member blocks direct messages")
	ErrDMRateLimited = errors.New("direct message rate limited")
)

type RateLimitError struct {
	RetryAfter time.Duration
	Err        error
}

func (e *RateLimitError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%v (retry after %s): %v", ErrDMRateLimited, e.RetryAfter, e.Err)
	}
	return fmt.Sprintf("%v (retry after %s)", ErrDMRateLimited, e.RetryAfter)
}

func (e *RateLimitError) Unwrap() []error {
	if e.Err != nil {
		return []error{ErrDMRateLimited, e.Err}
	}
	return []error{ErrDMRateLimited}
}

type DMSender interface {
	SendDM(ctx context.Context, userID, message string) error
}

type JobDMSender interface {
	SendJobDM(ctx context.Context, userID, message string) error
}

type DMNotifier interface {
	NotifyPendingDMs()
}

type DMWait func(ctx context.Context, d time.Duration) error

type DeliverDMsOption func(*DeliverDMs)

func WithDMPace(pace time.Duration) DeliverDMsOption {
	return func(d *DeliverDMs) {
		if pace > 0 {
			d.pace = pace
		}
	}
}

func WithOnDelivered(onDelivered func()) DeliverDMsOption {
	return func(d *DeliverDMs) { d.onDelivered = onDelivered }
}

type DeliverDMs struct {
	queue       PendingDMStore
	setup       SetupReader
	bundles     map[string]Messages
	sender      JobDMSender
	clock       Clock
	wait        DMWait
	logger      *slog.Logger
	pace        time.Duration
	onDelivered func()
}

func NewDeliverDMs(
	queue PendingDMStore,
	setup SetupReader,
	bundles map[string]Messages,
	sender JobDMSender,
	clock Clock,
	wait DMWait,
	logger *slog.Logger,
	opts ...DeliverDMsOption,
) (*DeliverDMs, error) {
	switch {
	case queue == nil:
		return nil, errors.New("deliver DMs needs a pending DM store")
	case setup == nil:
		return nil, errors.New("deliver DMs needs a setup reader")
	case len(bundles) == 0:
		return nil, errors.New("deliver DMs needs at least one message bundle")
	case sender == nil:
		return nil, errors.New("deliver DMs needs a DM sender")
	case clock == nil:
		return nil, errors.New("deliver DMs needs a clock")
	case wait == nil:
		return nil, errors.New("deliver DMs needs a wait function")
	}
	cloned := make(map[string]Messages, len(bundles))
	for locale, messages := range bundles {
		for _, key := range DMMessageKeys() {
			if strings.TrimSpace(messages[key]) == "" {
				return nil, fmt.Errorf("locale %s: %w: %s", locale, ErrMissingMessage, key)
			}
		}
		for _, token := range []string{"{title}", "{filters}", "{link}"} {
			if !strings.Contains(messages[MessageDMJobAlert], token) {
				return nil, fmt.Errorf("locale %s: %s must include %s", locale, MessageDMJobAlert, token)
			}
		}
		cloned[locale] = maps.Clone(messages)
	}
	d := &DeliverDMs{
		queue:   queue,
		setup:   setup,
		bundles: cloned,
		sender:  sender,
		clock:   clock,
		wait:    wait,
		logger:  logger,
	}
	for _, opt := range opts {
		opt(d)
	}
	return d, nil
}

func ForumPostLink(guildID, threadID string) string {
	if guildID == "" {
		return "<#" + threadID + ">"
	}
	return "https://discord.com/channels/" + guildID + "/" + threadID
}

func formatDMAlert(template, title, filters, link string) string {
	return strings.NewReplacer("{title}", title, "{filters}", filters, "{link}", link).Replace(template)
}

func (d *DeliverDMs) DeliverPending(ctx context.Context) error {
	record, found, err := d.setup.ReadSetup(ctx)
	if err != nil {
		return fmt.Errorf("read setup for DM delivery: %w", err)
	}
	if !found {
		return nil
	}
	messages, ok := d.bundles[record.Locale]
	if !ok {
		return fmt.Errorf("deliver DMs: no message bundle for locale %q", record.Locale)
	}
	pending, err := d.queue.PendingDMs(ctx)
	if err != nil {
		return fmt.Errorf("list pending DMs: %w", err)
	}
	if len(pending) == 0 {
		return nil
	}
	slices.SortStableFunc(pending, func(a, b PendingDM) int {
		return cmp.Compare(a.MissingFields, b.MissingFields)
	})

	template := messages[MessageDMJobAlert]
	var failures []error
	sentAttempted := false
	delivered := false
	for _, dm := range pending {
		if err := ctx.Err(); err != nil {
			failures = append(failures, fmt.Errorf("deliver DMs: %w", err))
			break
		}
		if d.isExpired(dm) {
			if rmErr := d.queue.RemovePendingDM(ctx, dm.UserID, dm.Fingerprint); rmErr != nil {
				d.logWarn(ctx, "cannot remove expired pending DM", dm, rmErr)
				failures = append(failures, rmErr)
			}
			continue
		}
		if !dm.Listed && dm.ThreadID == "" {
			continue
		}
		if sentAttempted && d.pace > 0 {
			if waitErr := d.wait(ctx, d.pace); waitErr != nil {
				failures = append(failures, fmt.Errorf("pace DM delivery: %w", waitErr))
				break
			}
		}
		sentAttempted = true
		link := ForumPostLink(record.GuildID, dm.ThreadID)
		if dm.Listed {
			link = markdownLink(dm.SourceName, dm.SourceURL)
		}
		text := formatDMAlert(template, dm.Title, matchedFilterLines(messages, dm.Matched), link)
		sent, stop, err := d.deliverOne(ctx, dm, text)
		delivered = delivered || sent
		if err != nil {
			failures = append(failures, err)
		}
		if stop {
			break
		}
	}
	if delivered && d.onDelivered != nil {
		d.onDelivered()
	}
	return errors.Join(failures...)
}

func (d *DeliverDMs) isExpired(dm PendingDM) bool {
	if dm.CreatedAt.IsZero() {
		return false
	}
	return !dm.CreatedAt.Add(PendingDMRetention).After(d.clock.Now())
}

func (d *DeliverDMs) deliverOne(ctx context.Context, dm PendingDM, text string) (sent, stop bool, err error) {
	err = d.sender.SendJobDM(ctx, dm.UserID, text)
	if err == nil {
		if rmErr := d.queue.SettlePendingDM(ctx, dm.UserID, dm.Fingerprint, DMDelivered); rmErr != nil {
			d.logError(ctx, "DM sent but queue entry was not removed", dm, rmErr)
			return true, false, fmt.Errorf("remove delivered pending DM: %w", rmErr)
		}
		return true, false, nil
	}
	stop, err = d.handleSendFailure(ctx, dm, err)
	return false, stop, err
}

func (d *DeliverDMs) handleSendFailure(ctx context.Context, dm PendingDM, err error) (bool, error) {
	if errors.Is(err, ErrDMBlocked) {
		d.logWarn(ctx, "skipping DM: member blocks direct messages", dm, nil)
		if rmErr := d.queue.SettlePendingDM(ctx, dm.UserID, dm.Fingerprint, DMRefused); rmErr != nil {
			d.logError(ctx, "cannot remove blocked DM queue entry", dm, rmErr)
			return false, fmt.Errorf("remove blocked pending DM: %w", rmErr)
		}
		return false, nil
	}
	if errors.Is(err, ErrDMRateLimited) {
		delay := retryAfterOf(err)
		d.logWarn(ctx, "DM delivery rate limited", dm, err)
		if waitErr := d.wait(ctx, delay); waitErr != nil {
			return true, errors.Join(fmt.Errorf("send DM rate limited: %w", err), fmt.Errorf("wait after DM rate limit: %w", waitErr))
		}
		return true, fmt.Errorf("send DM rate limited: %w", err)
	}
	d.logWarn(ctx, "DM delivery failed transiently", dm, err)
	return false, fmt.Errorf("send DM: %w", err)
}

func retryAfterOf(err error) time.Duration {
	var rl *RateLimitError
	if errors.As(err, &rl) && rl.RetryAfter > 0 {
		return rl.RetryAfter
	}
	return defaultDMRateLimitBackoff
}

func (d *DeliverDMs) logWarn(ctx context.Context, msg string, dm PendingDM, err error) {
	if d.logger == nil {
		return
	}
	if err != nil {
		d.logger.WarnContext(ctx, msg, "fingerprint", dm.Fingerprint, "thread_id", dm.ThreadID, "error", err)
		return
	}
	d.logger.WarnContext(ctx, msg, "fingerprint", dm.Fingerprint, "thread_id", dm.ThreadID)
}

func (d *DeliverDMs) logError(ctx context.Context, msg string, dm PendingDM, err error) {
	if d.logger == nil {
		return
	}
	d.logger.ErrorContext(ctx, msg, "fingerprint", dm.Fingerprint, "thread_id", dm.ThreadID, "error", err)
}
