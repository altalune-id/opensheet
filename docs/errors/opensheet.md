# opensheet error codes

Codes owned by opensheet's domain modules. The template codes live in [`README.md`](README.md); the
rules (append-only, `900`-`999` reserved) are the same, and `TestCodes_EveryRefIsDocumented` reads
every `docs/errors/*.md` file.

`CRD007` and `CRD009` are retired: encryption failures carry the template's `ENC001` and `ENC002`.
The `KEY` group of opensheet's own API keys is retired with them; key failures carry the template's
`APK` codes.

The data plane (`/api/v1/`) answers with these codes in a JSON envelope,
`{"error":{"code":"SHT013","message":"row not found"}}`, unlike the template's data plane, which
answers an opaque outcome word only. Every refusal is the masked `SHT001` 404, except:

| Status | Code     | When                                                                                      |
| ------ | -------- | ----------------------------------------------------------------------------------------- |
| `401`  | `TKN001` | an expired access token, before the path resolves                                         |
| `401`  | `GEN002` | an invalid access token (signature, key, audience, an ID token), before the path resolves |
| `503`  | `TKN002` | a credential check that cannot run: issuer, key store or membership store down            |

Both `401`s carry `WWW-Authenticate: Bearer error="invalid_token"` naming the API's RFC 9728 document.

## CRD — Credentials

| Code     | Constant                                     | Meaning                          |
| -------- | -------------------------------------------- | -------------------------------- |
| `CRD001` | `apperror.CodeCredentialNotFound`            | Credential Not Found             |
| `CRD002` | `apperror.CodeCredentialAlreadyExists`       | Credential Already Exists        |
| `CRD003` | `apperror.CodeCredentialInvalidName`         | Credential Invalid Name          |
| `CRD004` | `apperror.CodeCredentialInvalidKind`         | Credential Invalid Kind          |
| `CRD005` | `apperror.CodeCredentialInUse`               | Credential In Use                |
| `CRD006` | `apperror.CodeCredentialReauthNeeded`        | Credential Needs Reauthorization |
| `CRD008` | `apperror.CodeCredentialStateInvalid`        | Connect State Invalid Or Expired |
| `CRD010` | `apperror.CodeCredentialNotSealed`           | Credential Not Sealed            |
| `CRD011` | `apperror.CodeCredentialGoogleNotConfigured` | Google Connect Not Configured    |

## SPR — Spreadsheets

| Code     | Constant                                   | Meaning                        |
| -------- | ------------------------------------------ | ------------------------------ |
| `SPR001` | `apperror.CodeSpreadsheetNotFound`         | Spreadsheet Not Found          |
| `SPR002` | `apperror.CodeSpreadsheetAlreadyExists`    | Spreadsheet Already Registered |
| `SPR003` | `apperror.CodeSpreadsheetInvalidFileID`    | Spreadsheet Invalid File ID    |
| `SPR004` | `apperror.CodeSpreadsheetInvalidTitle`     | Spreadsheet Invalid Title      |
| `SPR005` | `apperror.CodeSpreadsheetNotWritable`      | Spreadsheet Not Writable       |
| `SPR006` | `apperror.CodeSpreadsheetProvisionInvalid` | Spreadsheet Provision Invalid  |

## SHT — Sheets

| Code     | Constant                                  | Meaning                       |
| -------- | ----------------------------------------- | ----------------------------- |
| `SHT001` | `apperror.CodeSheetNotFound`              | Sheet Not Found               |
| `SHT002` | `apperror.CodeSheetAlreadyExists`         | Sheet Slug Taken              |
| `SHT003` | `apperror.CodeSheetInvalidSlug`           | Sheet Invalid Slug            |
| `SHT004` | `apperror.CodeSheetInvalidVisibility`     | Sheet Invalid Visibility      |
| `SHT005` | `apperror.CodeSheetInvalidTTL`            | Sheet Invalid Cache TTL       |
| `SHT006` | `apperror.CodeSheetPublicDisabled`        | Public Sheets Disabled        |
| `SHT007` | `apperror.CodeSheetPayloadTooLarge`       | Sheet Payload Too Large       |
| `SHT008` | `apperror.CodeSheetTabNotFound`           | Sheet Tab Not Found           |
| `SHT009` | `apperror.CodeSheetNotWritable`           | Sheet Not Writable            |
| `SHT010` | `apperror.CodeSheetNoIDColumn`            | Sheet Has No ID Column        |
| `SHT011` | `apperror.CodeSheetAmbiguousIDColumn`     | Sheet ID Column Ambiguous     |
| `SHT012` | `apperror.CodeSheetDuplicateID`           | Sheet Duplicate ID            |
| `SHT013` | `apperror.CodeSheetRowNotFound`           | Sheet Row Not Found           |
| `SHT014` | `apperror.CodeSheetUnknownColumn`         | Sheet Unknown Column          |
| `SHT015` | `apperror.CodeSheetReadOnlyColumn`        | Sheet Read-Only Column        |
| `SHT016` | `apperror.CodeSheetInvalidRow`            | Sheet Invalid Row             |
| `SHT017` | `apperror.CodeSheetWriteInFlight`         | Sheet Write In Flight         |
| `SHT018` | `apperror.CodeSheetIdempotencyMismatch`   | Sheet Idempotency Mismatch    |
| `SHT019` | `apperror.CodeSheetInvalidTabTitle`       | Sheet Invalid Tab Title       |
| `SHT020` | `apperror.CodeSheetInvalidRowIndex`       | Sheet Invalid Row Index       |
| `SHT021` | `apperror.CodeSheetDuplicateColumn`       | Sheet Duplicate Column        |
| `SHT022` | `apperror.CodeSheetEmptyID`               | Sheet Empty Row ID            |
| `SHT023` | `apperror.CodeSheetContractViolation`     | Sheet Contract Violation      |
| `SHT024` | `apperror.CodeSheetInvalidRange`          | Sheet Invalid Cell Range      |
| `SHT025` | `apperror.CodeSheetNothingToFix`          | Sheet Nothing To Fix          |
| `SHT026` | `apperror.CodeSheetColumnNotEmpty`        | Sheet Column Not Empty        |
| `SHT027` | `apperror.CodeSheetIDMismatch`            | Sheet Row ID Mismatch         |
| `SHT028` | `apperror.CodeSheetBatchTooLarge`         | Sheet Batch Too Large         |
| `SHT029` | `apperror.CodeSheetSoftDeleteUnsupported` | Sheet Soft Delete Unsupported |
| `SHT030` | `apperror.CodeSheetPreconditionFailed`    | Sheet Precondition Failed     |
| `SHT031` | `apperror.CodeSheetInvalidClause`         | Sheet Invalid Filter Clause   |
| `SHT032` | `apperror.CodeSheetUnqueryableColumn`     | Sheet Unqueryable Column      |
| `SHT033` | `apperror.CodeSheetInvalidLimit`          | Sheet Invalid Row Limit       |
| `SHT034` | `apperror.CodeSheetInvalidCursor`         | Sheet Invalid Page Cursor     |
| `SHT035` | `apperror.CodeSheetUnknownQueryParam`     | Sheet Unknown Query Parameter |
| `SHT036` | `apperror.CodeSheetStaleCursor`           | Sheet Stale Page Cursor       |
| `SHT037` | `apperror.CodeSheetHintNotApplicable`     | Sheet Hint Not Applicable     |
| `SHT038` | `apperror.CodeSheetHintOperand`           | Sheet Invalid Hint Operand    |
| `SHT039` | `apperror.CodeSheetInvalidSort`           | Sheet Invalid Sort            |
| `SHT040` | `apperror.CodeSheetSortDepth`             | Sheet Sorted Walk Too Deep    |
| `SHT041` | `apperror.CodeSheetUnknownSortColumn`     | Sheet Unknown Sort Column     |

## GSH — Google Sheets

| Code     | Constant                              | Meaning                        |
| -------- | ------------------------------------- | ------------------------------ |
| `GSH001` | `apperror.CodeGoogleNotFound`         | Google Document Not Found      |
| `GSH002` | `apperror.CodeGooglePermissionDenied` | Google Permission Denied       |
| `GSH003` | `apperror.CodeGoogleQuotaExceeded`    | Google Quota Exceeded          |
| `GSH004` | `apperror.CodeGoogleUnavailable`      | Google Temporarily Unavailable |

## ROL — Roles and permissions

| Code     | Constant                              | Meaning                  |
| -------- | ------------------------------------- | ------------------------ |
| `ROL001` | `apperror.CodePermissionDenied`       | Permission Denied        |
| `ROL002` | `apperror.CodeRoleNotFound`           | Role Not Found           |
| `ROL003` | `apperror.CodeRoleInUse`              | Role In Use              |
| `ROL004` | `apperror.CodeRoleEscalation`         | Role Escalation          |
| `ROL005` | `apperror.CodeRoleInvalidPermission`  | Role Invalid Permission  |
| `ROL006` | `apperror.CodeRoleSystemOrg`          | Role System Org          |
| `ROL007` | `apperror.CodeRoleInvalidName`        | Role Invalid Name        |
| `ROL008` | `apperror.CodeRoleAlreadyExists`      | Role Already Exists      |
| `ROL009` | `apperror.CodeRoleStaleVersion`       | Role Stale Version       |
| `ROL010` | `apperror.CodeProjectGrantEmpty`      | Project Grant Empty      |
| `ROL011` | `apperror.CodeProjectGrantConflict`   | Project Grant Conflict   |
| `ROL012` | `apperror.CodeProjectGrantEscalation` | Project Grant Escalation |
| `ROL013` | `apperror.CodeRoleLastOwner`          | Role Last Owner          |

`ROL001` also refuses binding a Google account to anyone but the member who connected it, owners included, and to an API key whose scopes do not admit `credentials:write`.

## LIM — Limits

| Code     | Constant                    | Meaning       |
| -------- | --------------------------- | ------------- |
| `LIM001` | `apperror.CodeLimitReached` | Limit Reached |

`LIM001` is `FailedPrecondition`. Its detail carries `key`, `max` and `reason`; the message names the number, also for limits the console never shows.

## RTL — Rate limits

| Code     | Constant                   | Meaning      |
| -------- | -------------------------- | ------------ |
| `RTL001` | `apperror.CodeRateLimited` | Rate Limited |

`RTL001` is `ResourceExhausted`: HTTP `429` with `Retry-After` in whole seconds on the data plane and MCP, a `Retry-After` Connect header on the control plane, exit code `9` in the CLI. It covers failed credentials per client IP, calls per key or person and per org, one Google credential's calls, and an org's daily invites.

## USR — Users

The template's `USR` codes are in [`README.md`](README.md#usr--users). opensheet adds:

| Code     | Constant                          | Meaning              |
| -------- | --------------------------------- | -------------------- |
| `USR008` | `apperror.CodeUserSuspended`      | User Suspended       |
| `USR009` | `apperror.CodeUserStaffProtected` | User Staff Protected |

`USR008` is `PermissionDenied`: a suspended person sees it when they sign in or use their tokens, on every surface, a data-plane and MCP answer included; the message names the support address. Their API keys stop working with the masked answer for a bad key, so a key holder learns nothing about the account. `USR009` is `FailedPrecondition`: staff cannot suspend staff, themselves included.

## SUP — Support visits

| Code     | Constant                             | Meaning                 |
| -------- | ------------------------------------ | ----------------------- |
| `SUP001` | `apperror.CodeSupportReasonRequired` | Support Reason Required |
| `SUP002` | `apperror.CodeSupportVisitExpired`   | Support Visit Expired   |
| `SUP003` | `apperror.CodeSupportNotStaff`       | Support Not Staff       |
| `SUP004` | `apperror.CodeSupportReadOnly`       | Support Read Only       |
| `SUP005` | `apperror.CodeSupportHidden`         | Support Hidden          |

A support visit is console-only and read-only. `SUP004` refuses a change during a visit; `SUP005` refuses a page or action that would show Google user data, before any Google call. `SUP002` and `SUP003` are reserved: an expired visit ends with a redirect to `/admin`, and a caller who is not staff gets the same 404 as a missing page.

## APK — API keys

The template's `APK` codes are in [`README.md`](README.md#apk--api-keys). opensheet adds:

| Code     | Constant                          | Meaning                |
| -------- | --------------------------------- | ---------------------- |
| `APK013` | `apperror.CodeAPIKeyScopeNotHeld` | API Key Scope Not Held |
