package zohocpaas

// Email-specific error categories in the Zoho send API references.
// See https://www.zoho.com/cpaas/help/api/email-api-error-codes.html.
const (
	EmailCodeInvalidRequest   ErrorCode = "TM_3004"
	EmailCodeCreditsExhausted ErrorCode = "TM_5001"
)

// Email-specific subcodes can accompany shared categories such as [CodeAccessDenied].
const (
	EmailDetailInvalidJSON            DetailCode = "SM_101"
	EmailDetailInvalidMIMEType        DetailCode = "SM_120"
	EmailDetailInvalidTemplateKey     DetailCode = "MTR_101"
	EmailDetailCreditsExpired         DetailCode = "LE_101"
	EmailDetailTrialLimitExceeded     DetailCode = "SM_133"
	EmailDetailDailyLimitExceeded     DetailCode = "SMI_115"
	EmailDetailAccountBlocked         DetailCode = "AE_101"
	EmailDetailSenderDomainUnverified DetailCode = "SM_111"
	EmailDetailInvalidFieldValue      DetailCode = "SM_113"
	EmailDetailAccountPendingApproval DetailCode = "SM_128"
	EmailDetailCountLimitExceeded     DetailCode = "SM_127"
)
