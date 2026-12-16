# Email API contract review

The baseline in [email.txt](email.txt) covers the JSON request and responses for
`POST /v1.1/email` in Zoho CPaaS 1.1.0 (OpenAPI 3.0.3). It includes optional fields
that the SDK does not yet expose. The SDK and its public types remain handwritten.

## Run a comparison

From the repository root, run the live check or supply a JSON file from
[Zoho's OpenAPI download page](https://www.zoho.com/cpaas/help/api/download-oas.html).

```sh
go test -count=1 -v -run OpenAPI -args -zoho-openapi=live
go test -count=1 -v -run OpenAPI -args -zoho-openapi=/absolute/path/to/oas.json
```

The manual test checks the API server path, operation ID, deprecation flag, API key
header, request body requirement, JSON field types, required properties, and response
statuses. It resolves local schema references. Descriptions, unrelated examples, validation
constraints such as maximum lengths, and unrelated endpoints are outside its scope.

Without the flag, `go test ./...` runs the offline check only. It compares a serialized
email request with the baseline and checks the types of the response fields used for
the request ID and email errors. The regular send and error tests exercise decoding.

## Error codes

For 4xx, 5xx, and default responses, the comparison records schema-level `example`
and `enum` values on `code`, `error_code`, and `sub_code` fields, including nested details.
Enum values are sorted so reordering alone does not trigger a change. The comparison
ignores free text, whole-response examples, and schemas used exclusively by other operations.

Zoho currently supplies only `400.data.error_code.example` for this operation. The offline
test passes that value through the SDK decoder and checks it against `EmailCodeInvalidRequest`.
An example is illustrative. Review any change before updating the expected constant.
The [email error table](https://www.zoho.com/cpaas/help/api/email-api-error-codes.html)
and [idempotency reference](https://www.zoho.com/cpaas/help/idempotency_key.html)
remain the sources for the full list. Review these manually when updating the snapshot.
Keep `TestSharedErrorCodes` and `TestEmailErrorCodes` in sync with the reviewed mappings.

### Channel scope

Compare each primary code and subcode independently. Use a shared name only where the
same value has a common meaning across multiple channels. The following evidence covers
the 28 constants used by email. Scope reflects the available documentation, which can change.

| Scope | Codes | Evidence |
| --- | --- | --- |
| Shared | `TM_3201`, `TM_3301`, `TM_3501`, `TM_3601`, `TM_4001`, `GE_102`, `SERR_157` | [SMS API](https://www.zoho.com/cpaas/help/api/send-an-sms.html) and the OpenAPI descriptions for SMS, WhatsApp, and Voice error responses and details. Coverage varies by channel. |
| Shared | `TM_7001`, `TM_8001`, `SM_158`, `SM_129` | The idempotency reference covers all four send APIs. Size limits can also apply to other fields. |
| Shared | `GE_122` | Invalid field value. The idempotency reference covers keys. [WhatsApp](https://www.zoho.com/cpaas/help/api/whatsapp-api-error-codes.html) also uses it for incompatible attachments. |
| Shared | `SERR_156` | IP restrictions in the [SMS](https://www.zoho.com/cpaas/help/api/sms-api-error-codes.html), WhatsApp and [Voice](https://www.zoho.com/cpaas/help/api/voice-api-error-codes.html) references. |
| Shared | `UE_106`, `LE_102` | WhatsApp also reports invalid file cache keys and exhausted credits. SMS documents exhausted credits too. |
| Email | `TM_3004`, `TM_5001` | The reviewed send references document these categories for email. The credit subcode `LE_102` is shared. |
| Email | `SM_101`, `SM_120`, `MTR_101`, `LE_101`, `SM_133`, `SMI_115`, `AE_101`, `SM_111`, `SM_113`, `SM_128`, `SM_127` | The email table documents these specific subcodes. A similar issue under a different code does not establish a shared mapping. |

The SDK supplies `RequestError.Channel` from the originating service. It is independent of
the code classification and is outside the OpenAPI response schema.

## Review a change

1. Inspect each added, removed, or changed path against the
   [Send Email reference](https://www.zoho.com/cpaas/help/api/email-sending.html).
   Even optional additions trigger review. They do not require new SDK features.
2. Update the implementation, tests, and public documentation if the change affects
   supported behavior. Investigate changes to authentication or versioned paths separately.
3. Edit only the reviewed lines in `email.txt` and update the version above as appropriate.
   Each line contains a path, JSON type, and optional alphabetically sorted required fields.
   Error metadata lines use a JSON value instead of a type.
   Array items use `[]`, map values use `.*`, and response paths start with the HTTP status.
4. Repeat the comparison and run the complete test suite. Neither command updates the baseline.

## Known gaps

- Zoho documents [idempotency keys](https://www.zoho.com/cpaas/help/idempotency_key.html)
  separately. The offline check excludes `request.idempotency_key` while the email tests
  cover its serialization and length limit. Revisit this exception if Zoho adds the field.
- The specification lists only 201 and 400 for sending email. Keep independent tests for
  other status codes, duplicate keys, and alternative error formats.
- Webhooks and [email error subcodes](https://www.zoho.com/cpaas/help/api/email-api-error-codes.html)
  have separate documentation and tests.
