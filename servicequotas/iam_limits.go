package servicequotas

import (
	"log"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/iam"
	"github.com/aws/aws-sdk-go/service/servicequotas"
)

// IAMUsageCheck checks IAM-related quotas and usage
type IAMUsageCheck struct {
	session             *session.Session
	serviceQuotasClient *servicequotas.ServiceQuotas
}

// Usage fetches IAM quotas and current usage for IAM roles
func (c *IAMUsageCheck) Usage() ([]QuotaUsage, error) {
	var usages []QuotaUsage
	iamClient := iam.New(c.session)

	// 🔹 Fetch IAM Role count with pagination
	totalRoles := 0
	err := iamClient.ListRolesPages(&iam.ListRolesInput{}, func(page *iam.ListRolesOutput, lastPage bool) bool {
		totalRoles += len(page.Roles)
		return !lastPage
	})
	if err != nil {
		log.Printf("❌ Failed to list IAM Roles: %v", err)
		return usages, err
	}
	log.Printf("✅ Total IAM Roles: %d", totalRoles)

	// 🔹 Get IAM Roles quota
	roleQuota := getQuotaValue(c.serviceQuotasClient, "iam", "L-FE177D64") // IAM Roles quota code
	if roleQuota != nil {
		usages = append(usages, QuotaUsage{
			Name:        "iam_roles",
			Description: "Maximum number of IAM Roles allowed.",
			Quota:       *roleQuota,
			Usage:       float64(totalRoles),
		})
	}

	return usages, nil
}

// getQuotaValue fetches service quota, handling missing quotas gracefully
func getQuotaValue(client *servicequotas.ServiceQuotas, serviceCode, quotaCode string) *float64 {
	resp, err := client.GetServiceQuota(&servicequotas.GetServiceQuotaInput{
		ServiceCode: aws.String(serviceCode),
		QuotaCode:   aws.String(quotaCode),
	})
	if err != nil {
		log.Printf("⚠️ Failed to fetch quota (%s) for service %s: %v", quotaCode, serviceCode, err)
		return nil
	}
	return resp.Quota.Value
}

// NewIAMUsageCheck creates a new instance
func NewIAMUsageCheck(sess *session.Session) *IAMUsageCheck {
	return &IAMUsageCheck{
		session:             sess,
		serviceQuotasClient: servicequotas.New(sess),
	}
}
