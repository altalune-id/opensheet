---
title: Privacy Policy
updated: 2026-12-01
summary:
  - OpenSheet keeps your account details, your settings and a cached copy of the tabs you publish.
  - OpenSheet can open only the Google spreadsheets you pick or that it created, never your whole Drive.
  - Your Google tokens are encrypted. API keys are stored only as hashes.
  - Support staff can open a short, read-only visit to your organization; it is logged, your owners are emailed, and staff never see your sheet content or Google account details.
  - OpenSheet never sells your data and uses no analytics or tracking cookies.
  - You can ask to see, correct or delete your data under Indonesian law.
---

This notice explains what personal data OpenSheet keeps, why, who else sees it, and how you can see, change or delete it. It follows Indonesia's Personal Data Protection Law (Law No. 27 of 2022). The Terms of Service are the agreement you accept; this page tells you how your data is handled under it.

## 1. Who is responsible

OpenSheet is run by an individual under the altalune.id name ("the operator", "we"). The operator decides how your personal data is used and is responsible for it.

## 2. What we collect

**Your account.** Email address, display name, avatar address and the ID that the Altalune identity service gives you when you sign in. If you use a local password, we keep only a hash of it. We also keep your language, theme and color mode, which tips you dismissed, the last project you opened, and when you accepted the terms.

**Your organizations.** The organizations and projects you belong to, your role in each, your access to each project, and invites. An invite holds the email address it was sent to, the role offered and its expiry, which is 7 days.

**Your Google connection.** When you connect a Google account, OpenSheet asks Google only for the `drive.file` and `email` permissions. We store the refresh token Google returns, or a service-account key that you upload. We do not store access tokens: OpenSheet asks Google for a new one each time it needs one.

**Your sheet content.** OpenSheet reads the tabs you publish and keeps a copy of the rows so the API can answer fast. Section 7 explains how long.

**Activity log.** A record of security changes in your organization, such as members, roles, invites, API keys, Google connections, write access and staff visits.

**API keys and personal tokens.** We store a hash of each key, never the key itself, plus a short prefix and its last characters so you can tell keys apart. We also keep each key's scopes, expiry, last-used time and whether it was revoked.

**Request logs.** For each request we log the method, path, status, duration and IP address.

We do not use analytics or tracking cookies.

## 3. Why we use it

We use your account, organization, Google and sheet data to provide OpenSheet to you under the Terms of Service. Without it, we cannot sign you in, connect your sheets or serve your API.

We use request logs because we have a legitimate interest in keeping OpenSheet running and secure: to find faults, stop abuse and investigate attacks.

We send email to deliver invites to the people you invite, and to tell you about changes to the Terms of Service, this notice or fees.

## 4. Google data

OpenSheet can open only the spreadsheets you pick in the Google Picker or that OpenSheet created. It cannot see the rest of your Drive. We use Google data only to read and write the sheets you publish, and to show you which Google account is connected.

When a member of a project opens the Google Picker, OpenSheet gives that member's browser a short-lived Google access token so the Picker can list their files. Members of a project with the right role can use that project's Google connection.

OpenSheet's use and transfer of information received from Google APIs adheres to the [Google API Services User Data Policy](https://developers.google.com/terms/api-services-user-data-policy), including the Limited Use requirements.

## 5. Who we share it with

We never sell your data. We share it only with the services we need to run OpenSheet, and only for that purpose:

- **Google**, for Drive, Sheets and the Picker. The Picker loads from apis.google.com.
- **The Altalune identity service**, which signs you in.
- **Resend**, which delivers our emails.
- **Railway**, our hosting provider, which runs the servers and the job queue.
- **Neon**, which runs the database.

We may also share data when the law requires it.

## 6. Storage and security

Google refresh tokens and service-account keys are encrypted at rest with AES-256-GCM. API keys and passwords are stored only as hashes.

The cached copy of your sheet rows is not encrypted at rest. Section 7 explains how long it is kept.

Our staff can open your organization only to answer a support request, to investigate abuse or a security problem, or when the law requires it. Each visit needs a written reason and ends after 60 minutes unless staff renew it. The owners of the organization are emailed when it starts, and every visit is listed in the organization's Activity page. A visit is read-only. During a visit staff see your members, projects, keys and settings, never sheet rows, spreadsheet or file names, tab names, Google account emails or Google tokens. Our hosting providers store the data for us. No one else is given access.

**Activity log.** OpenSheet records who made each security change in your organization and when. Members who manage the organization's members across all its projects, usually owners and admins, can read it in the Activity page.

**Suspension.** Staff can suspend an account that breaks the Terms of Service. While it is suspended, it cannot sign in, and its tokens and the API keys it created stop working. Limit changes and suspensions are kept in a separate platform log.

## 7. How long we keep it

**Sheet cache.** OpenSheet keeps a copy of the rows of each tab you publish in its database so the API can answer fast. The copy refreshes after 30 seconds by default, or after up to 24 hours if you set it. If Google is unreachable, OpenSheet serves the last copy for up to 24 hours after it expires. An expired copy is deleted about 24 hours after it expires, and at once when you delete the sheet. Rows you write through the API are also kept for 24 hours so a repeated request is not applied twice.

**Things you delete.** You can delete spreadsheets, sheets and Google connections, revoke API keys and invites, and remove members if you are an admin. Deleting something in OpenSheet never changes your Google file.

**Account, organization and project.** We keep these while you use OpenSheet. There is no delete button for them yet. Ask the operator and we will delete them.

**Activity log.** Kept for at least 1 year, also after an organization is deleted, so its history stays complete. It holds ids, roles, settings and the emails of who acted and who was invited, never sheet content, file names or Google account emails.

**Breaches.** If a breach exposes your personal data, we tell you, and the authority where the law requires it, within 3 x 24 hours of finding it.

**Request logs.** Kept by our hosting provider for a limited time, then deleted.

**Backups.** Deleted data can stay in the routine database backups kept by our hosting provider for a limited time. It is then overwritten.

## 8. Your rights

Under Indonesia's Personal Data Protection Law, you can:

- ask for a copy of the personal data we hold about you;
- ask us to correct data that is wrong or incomplete;
- ask us to delete your data, or to stop processing it;
- withdraw OpenSheet's access to your Google account, in your Google account settings or by deleting the connection in OpenSheet;
- complain to us, or to the authority that oversees personal data protection in Indonesia.

To use these rights, email %CONTACT% from the address on your account. We may ask you to prove who you are. We answer within 3 x 24 hours, as Indonesian law requires.

## 9. Cookies

OpenSheet uses only cookies it needs to work:

- a session cookie that keeps you signed in for up to 12 hours;
- short-lived cookies that protect sign-in and the Google connect step;
- cookies that remember your theme and language.

We do not use cookies for analytics or advertising.

## 10. Children

OpenSheet is not for anyone under 18, or under the age of legal adulthood where they live if that is higher. We do not knowingly collect data from children. If you think a child has given us data, contact us and we will delete it.

## 11. Data outside Indonesia

Our hosting provider and the services in Section 5 may store or process your data outside Indonesia. We use them only for the purposes in this notice.

## 12. Changes to this notice

We may update this notice. When we make a change that matters, we will email the address on your account and update the date at the top of this page.

## 13. Contact

Questions about your data, and requests to see, correct or delete it, go to the operator of OpenSheet.

Email: %CONTACT%
