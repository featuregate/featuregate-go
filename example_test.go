package featuregate_test

import (
	"fmt"
	"log"

	featuregate "github.com/featuregate/featuregate-go"
)

func ExampleClient() {
	client, err := featuregate.New(featuregate.Config{Flags: featuregate.Flags{
		"checkout": {DefaultValue: true},
	}})

	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(client.Bool("checkout", false))
	// Output: true
}

func ExampleClient_WithContext() {
	client, err := featuregate.New(featuregate.Config{Flags: featuregate.Flags{
		"pro-checkout": {
			DefaultValue: false,
			Rules: []featuregate.Rule{{
				Conditions: []featuregate.Condition{featuregate.ScalarCondition{
					AttributePath: "account.plan",
					Operator:      featuregate.OperatorEquals,
					Value:         "pro",
				}},
				Value: true,
			}},
		},
	}})

	if err != nil {
		log.Fatal(err)
	}

	context, err := featuregate.NewEvaluationContext("customer-123", map[string]any{
		"account": map[string]any{"plan": "pro"},
	})

	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(client.WithContext(context).Bool("pro-checkout", false))
	// Output: true
}
