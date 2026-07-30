// Package servicequotas implements logic for retrieving quotas for specific AWS services
package servicequotas

import (
	"errors"
	"fmt"
	"log"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/endpoints"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/ec2"
	"github.com/aws/aws-sdk-go/service/lambda"
	awsservicequotas "github.com/aws/aws-sdk-go/service/servicequotas"
)

// Errors returned from this package
var (
	ErrInvalidRegion       = errors.New("invalid region")
	ErrFailedToListQuotas  = errors.New("failed to list quotas")
	ErrFailedToGetUsage    = errors.New("failed to get usage")
	ErrFailedToConvertCidr = errors.New("failed to convert CIDR block from string to int")
)

// List of AWS services we fetch quotas for
func allServices() []string {
	return []string{"ec2", "vpc", "network-firewall", "elasticloadbalancing", "kinesis", "rds"}
}

// UsageCheck is an interface for retrieving service quota usage
type UsageCheck interface {
	Usage() ([]QuotaUsage, error) // Returns quota usage or an error
}

func newUsageChecks(sess *session.Session, region string) (map[string]UsageCheck, []UsageCheck) {
	ec2Client := ec2.New(sess)
	lambdaClient := lambda.New(sess)
	// iamCheck := NewIAMUsageCheck(sess)

	serviceQuotasUsageChecks := map[string]UsageCheck{
		"L-0EA8095F": &RulesPerSecurityGroupUsageCheck{ec2Client},
		"L-2AFB9258": &SecurityGroupsPerENIUsageCheck{ec2Client},
		"L-E79EC296": &SecurityGroupsPerRegionUsageCheck{ec2Client},
		"L-34B43A08": &StandardSpotInstanceRequestsUsageCheck{ec2Client},
		"L-1216C47A": &RunningOnDemandStandardInstancesUsageCheck{ec2Client},
	}

	otherUsageChecks := []UsageCheck{
		&AvailableIpsPerSubnetUsageCheck{ec2Client},
		&LambdaConcurrentExecutionsLimitCheck{lambdaClient},
		NewFirewallUsageCheck(sess, region),
		NewNlbUsageCheck(sess, region),
		NewKinesisShardsUsageCheck(sess, region),
		NewRDSUsageCheck(sess, region),
		NewElasticIPUsageCheck(sess, region),
		NewVPCPeeringUsageCheck(sess, region),
		NewNATUsageCheck(sess, region),
	}

	return serviceQuotasUsageChecks, otherUsageChecks
}

// QuotaUsage represents service quota usage
type QuotaUsage struct {
	Name         string            // Quota name
	ResourceName *string           // Resource identifier
	Description  string            // Description of the quota
	Usage        float64           // Current usage
	Quota        float64           // Maximum allowed quota
	Tags         map[string]string // Metadata key-value pairs
}

// Identifier returns a unique identifier for quota usage
func (q QuotaUsage) Identifier() string {
	if q.ResourceName != nil {
		return *q.ResourceName
	}
	return q.Name
}

// ServiceQuotas is an implementation for retrieving service quotas
type ServiceQuotas struct {
	session                  *session.Session
	region                   string
	isAwsChina               bool
	quotasService            *awsservicequotas.ServiceQuotas
	serviceQuotasUsageChecks map[string]UsageCheck
	otherUsageChecks         []UsageCheck
}

// QuotasInterface defines methods to fetch AWS service quotas and usage
type QuotasInterface interface {
	QuotasAndUsage() ([]QuotaUsage, error)
}

// NewServiceQuotas initializes a ServiceQuotas instance for a given region/profile
func NewServiceQuotas(region, profile string) (QuotasInterface, error) {
	validRegion, isChina := isValidRegion(region)
	if !validRegion {
		return nil, fmt.Errorf("%w: failed to create ServiceQuotas", ErrInvalidRegion)
	}

	log.Printf("Creating AWS session for region: %s", region) // Debug log

	opts := session.Options{
		SharedConfigState: session.SharedConfigEnable,
		Config:            aws.Config{Region: aws.String(region)}, // Explicitly set region
	}
	if profile != "" {
		opts.Profile = profile
	}

	awsSession, err := session.NewSessionWithOptions(opts)
	if err != nil {
		return nil, err
	}

	log.Printf("AWS session initialized with region: %s", *awsSession.Config.Region) // Debug log

	quotasService := awsservicequotas.New(awsSession, aws.NewConfig().WithRegion(region))
	log.Printf("ServiceQuotas client initialized for region: %s", region) // Debug log

	serviceQuotasChecks, otherChecks := newUsageChecks(awsSession, region)

	if isChina {
		log.Println("AWS China currently doesn't support service quotas, disabling...")
	}

	return &ServiceQuotas{
		session:                  awsSession,
		region:                   region,
		quotasService:            quotasService,
		serviceQuotasUsageChecks: serviceQuotasChecks,
		isAwsChina:               isChina,
		otherUsageChecks:         otherChecks,
	}, nil
}

// Checks if the provided AWS region is valid
func isValidRegion(region string) (bool, bool) {
	for _, partition := range endpoints.DefaultPartitions() {
		_, ok := partition.Regions()[region]
		if ok {
			return true, partition.ID() == endpoints.AwsCnPartitionID
		}
	}
	return false, false
}

// Fetches service quotas and usage for a given AWS service
func (s *ServiceQuotas) quotasForService(service string) ([]QuotaUsage, error) {
	var serviceQuotaUsages []QuotaUsage
	var usageErr error

	params := &awsservicequotas.ListServiceQuotasInput{ServiceCode: aws.String(service)}
	err := s.quotasService.ListServiceQuotasPages(params,
		func(page *awsservicequotas.ListServiceQuotasOutput, lastPage bool) bool {
			if page != nil {
				for _, quota := range page.Quotas {
					if check, ok := s.serviceQuotasUsageChecks[*quota.QuotaCode]; ok {
						quotaUsages, err := check.Usage()
						if err != nil {
							usageErr = err
							return false // Stop paging on error
						}

						for _, quotaUsage := range quotaUsages {
							quotaUsage.Quota = *quota.Value
							serviceQuotaUsages = append(serviceQuotaUsages, quotaUsage)
						}
					}
				}
			}
			return !lastPage
		},
	)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrFailedToListQuotas, err)
	}

	if usageErr != nil {
		return nil, usageErr
	}

	return serviceQuotaUsages, nil
}

// QuotasAndUsage returns all service quota usage data
func (s *ServiceQuotas) QuotasAndUsage() ([]QuotaUsage, error) {
	var allQuotaUsages []QuotaUsage

	if !s.isAwsChina {
		for _, service := range allServices() {
			serviceQuotas, err := s.quotasForService(service)
			if err != nil {
				return nil, err
			}
			allQuotaUsages = append(allQuotaUsages, serviceQuotas...)
		}
	}

	for _, check := range s.otherUsageChecks {
		quotas, err := check.Usage()
		if err != nil {
			return nil, err
		}
		allQuotaUsages = append(allQuotaUsages, quotas...)
	}

	return allQuotaUsages, nil
}
