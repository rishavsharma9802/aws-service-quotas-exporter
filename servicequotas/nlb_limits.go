package servicequotas

import (
	"log"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/awserr"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/elbv2"
	"github.com/aws/aws-sdk-go/service/servicequotas"
)

type NLBUsageCheck struct {
	session             *session.Session
	serviceQuotasClient *servicequotas.ServiceQuotas
	Region              string
}

// Usage fetches NLB quotas and current usage
func (c *NLBUsageCheck) Usage() ([]QuotaUsage, error) {
	var usages []QuotaUsage
	var totalNlb int

	log.Printf("🔍 Checking NLB usage in region: %s", c.Region)

	// Create ELBv2 client
	elbClient := elbv2.New(c.session)

	// Describe Network Load Balancers
	output, err := elbClient.DescribeLoadBalancers(&elbv2.DescribeLoadBalancersInput{})
	if err != nil {
		if awsErr, ok := err.(awserr.Error); ok && awsErr.Code() == "Throttling" {
			log.Printf("⚠️ Throttling error while listing NLBs in region %s. Skipping...", c.Region)
			return usages, nil // Continue with other services
		}
		log.Printf("❌ Failed to list NLBs in region %s: %v", c.Region, err)
		return usages, err
	}

	// Count the number of Network Load Balancers
	for _, lb := range output.LoadBalancers {
		if *lb.Type == "network" {
			totalNlb++
		}
	}
	log.Printf("✅ Found %d Network Load Balancers in region %s", totalNlb, c.Region)

	// Fetch NLB quota
	quotaResp, err := c.serviceQuotasClient.GetServiceQuota(&servicequotas.GetServiceQuotaInput{
		ServiceCode: aws.String("elasticloadbalancing"),
		QuotaCode:   aws.String("L-69A177A2"), // AWS Quota Code for NLBs per region
	})
	if err != nil {
		if awsErr, ok := err.(awserr.Error); ok && awsErr.Code() == "Throttling" {
			log.Printf("⚠️ Throttling error while fetching NLB quota in region %s. Skipping...", c.Region)
			return usages, nil // Continue with other services
		}
		log.Printf("⚠️ Failed to fetch NLB quota: %v", err)
		return usages, err
	}

	quotaValue := *quotaResp.Quota.Value
	log.Printf("🔹 NLB Quota Limit: %.0f", quotaValue)

	usages = append(usages, QuotaUsage{
		Name:        "nlb",
		Description: "Maximum number of Network Load Balancers allowed per region.",
		Quota:       quotaValue,
		Usage:       float64(totalNlb),
	})

	return usages, nil
}

// NewNlbUsageCheck initializes a new NLBUsageCheck instance
func NewNlbUsageCheck(sess *session.Session, region string) *NLBUsageCheck {
	return &NLBUsageCheck{
		session:             sess,
		serviceQuotasClient: servicequotas.New(sess),
		Region:              region,
	}
}
