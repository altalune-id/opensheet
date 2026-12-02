package boot

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"altalune.id/opensheet/internal/org"
	"altalune.id/opensheet/internal/platform/queue"
	"altalune.id/opensheet/internal/platform/tenant"
	webhandlers "altalune.id/opensheet/internal/web/handlers"
	"altalune.id/opensheet/mailer"
)

func supportNotifyJob() queue.Job { return queue.Job{Name: "support.notify", Version: 1} }

type ownerLister interface {
	ListMemberProfiles(ctx context.Context, orgID uuid.UUID) ([]*org.MemberProfile, error)
}

type supportNotifier struct {
	orgs ownerLister
	mail mailer.Mailer
}

func (n supportNotifier) ConsumerHandlers() []queue.Handler {
	return []queue.Handler{{Job: supportNotifyJob(), Handle: n.handle}}
}

// NOTE: a retry after a partial send mails every owner again; track per-recipient delivery if owners complain of duplicates.
func (n supportNotifier) handle(ctx context.Context, m queue.Message) error {
	notice, err := queue.Decode[webhandlers.SupportNotice](m)
	if err != nil {
		return queue.Permanent(err)
	}
	return notifyOwners(tenant.Into(ctx, tenant.Context{OrgID: notice.OrgID}), n.orgs, n.mail, notice)
}

func notifyOwners(ctx context.Context, orgs ownerLister, mail mailer.Mailer, notice webhandlers.SupportNotice) error {
	members, err := orgs.ListMemberProfiles(ctx, notice.OrgID)
	if err != nil {
		return err
	}
	var errs []error
	for _, mp := range members {
		if mp.Role != org.RoleOwner || mp.Email == "" {
			continue
		}
		errs = append(errs, mail.Send(ctx, mailer.Message{To: mp.Email, Subject: notice.Subject, TextBody: notice.Body}))
	}
	return errors.Join(errs...)
}

// SECURITY: owners always hear of a visit; with the queue off the notice is sent inline instead of being dropped.
func supportNotify(q *queue.Client, orgs ownerLister, mail mailer.Mailer) func(context.Context, webhandlers.SupportNotice) error {
	return func(ctx context.Context, n webhandlers.SupportNotice) error {
		if q.Enabled() {
			return q.Submit(ctx, supportNotifyJob(), n)
		}
		return notifyOwners(tenant.Into(ctx, tenant.Context{OrgID: n.OrgID}), orgs, mail, n)
	}
}
