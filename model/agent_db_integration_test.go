package model

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// Use a dedicated, empty test database; this test opens separate pools like different replicas.
func TestAgentAllocationAcrossSQLPools(t *testing.T) {
	for _, engine := range []string{"mysql", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			dsn := os.Getenv("TEST_AGENT_" + map[string]string{"mysql": "MYSQL", "postgres": "POSTGRES"}[engine] + "_DSN")
			if dsn == "" {
				t.Skip("external dedicated SQL database not configured")
			}
			dialect := func() gorm.Dialector {
				if engine == "postgres" {
					return postgres.Open(dsn)
				}
				return mysql.Open(dsn)
			}
			first, err := gorm.Open(dialect(), &gorm.Config{})
			require.NoError(t, err)
			second, err := gorm.Open(dialect(), &gorm.Config{})
			require.NoError(t, err)
			for _, conn := range []*gorm.DB{first, second} {
				s, err := conn.DB()
				require.NoError(t, err)
				t.Cleanup(func() { _ = s.Close() })
			}
			oldSQLite, oldMySQL, oldPostgres := common.UsingSQLite, common.UsingMySQL, common.UsingPostgreSQL
			common.UsingSQLite, common.UsingMySQL, common.UsingPostgreSQL = false, engine == "mysql", engine == "postgres"
			initCol()
			t.Cleanup(func() {
				common.UsingSQLite, common.UsingMySQL, common.UsingPostgreSQL = oldSQLite, oldMySQL, oldPostgres
				initCol()
			})
			require.NoError(t, first.AutoMigrate(&User{}, &AgentQuotaTransfer{}, &Task{}))
			require.NoError(t, first.AutoMigrate(&User{}, &AgentQuotaTransfer{}, &Task{}))
			a := User{Username: "test-reseller", AffCode: "test-reseller", Password: "fixture", Role: common.RoleAgentUser, Quota: 100}
			require.NoError(t, first.Create(&a).Error)
			var buyers []User
			for i := range 4 {
				name := fmt.Sprintf("test-buyer-%d", i)
				buyers = append(buyers, User{Username: name, AffCode: name, Password: "fixture", AgentId: a.Id})
			}
			require.NoError(t, first.Create(&buyers).Error)
			var wg sync.WaitGroup
			results := make(chan error, len(buyers))
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			for i, b := range buyers {
				wg.Add(1)
				go func() {
					defer wg.Done()
					conn := []*gorm.DB{first, second}[i%2]
					err := conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
						if _, err := lockAgent(tx, a.Id); err != nil {
							return err
						}
						if _, err := lockedAgentCustomer(tx, a.Id, b.Id); err != nil {
							return err
						}
						if err := changeAgentQuotaRow(tx, a.Id, -40, 0); err != nil {
							return err
						}
						return changeAgentQuotaRow(tx, b.Id, 40, 0)
					})
					results <- err
				}()
			}
			wg.Wait()
			close(results)
			require.NoError(t, ctx.Err())
			wins := 0
			for err := range results {
				if err == nil {
					wins++
				} else {
					require.ErrorIs(t, err, ErrAgentQuotaUnavailable)
				}
			}
			require.Equal(t, 2, wins)
			require.NoError(t, second.First(&a, a.Id).Error)
			require.Equal(t, 20, a.Quota)
		})
	}
}
