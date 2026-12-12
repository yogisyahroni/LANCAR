package main

import (
	"log"
	"os"

	"tembus/order-service/internal/featureflags"
	"tembus/order-service/internal/infrastructure/eventbus"
	"tembus/order-service/internal/infrastructure/payment_gateway"
	"tembus/order-service/internal/infrastructure/queue"
	"tembus/order-service/internal/repository"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	_ "tembus/order-service/internal/handler/docs"
)

// phaseRepositories mirrors the matching span of the original straight-line main.
func (a *app) phaseRepositories() {
	// Repositories
	a.configRepo = repository.NewPostgresConfigRepo(sqlx.NewDb(a.db, "postgres"), sqlx.NewDb(a.readDB, "postgres"))
	a.pgRepo = repository.NewPostgresRepository(a.db, a.readDB, a.configRepo)
	a.redisRepo = repository.NewRedisRepository(a.rdb)
	a.mapsRepo, a.err = repository.NewMapsRepository(a.mapsKey)
	if a.err != nil {
		log.Fatal("Failed to initialize maps repository:", a.err)
	}
	a.paymentRepo = repository.NewPostgresPaymentRepo(sqlx.NewDb(a.db, "postgres"))
	a.payoutRepo = repository.NewPostgresPayoutRepo(sqlx.NewDb(a.db, "postgres"), sqlx.NewDb(a.readDB, "postgres"))
	a.refundRepo = repository.NewPostgresRefundRepo(sqlx.NewDb(a.db, "postgres"), sqlx.NewDb(a.readDB, "postgres"))
	a.slaRepo = repository.NewPostgresSLARepo(sqlx.NewDb(a.db, "postgres"), sqlx.NewDb(a.readDB, "postgres"))
	a.insuranceRepo = repository.NewInsuranceRepository(sqlx.NewDb(a.db, "postgres"))
	a.relayRepo = repository.NewCourierPerformanceRepository(sqlx.NewDb(a.db, "postgres"), a.rdb)
	a.analyticsRepo = repository.NewAnalyticsRepository(sqlx.NewDb(a.readDB, "postgres")) // Analytics uses read replica
	a.paymentLinkRepo = repository.NewPaymentLinkRepository(a.db)
	a.resiTemplateRepo = repository.NewResiTemplateRepository(a.db)
	a.midtransConfig = payment_gateway.MidtransConfig{
		ServerKey: os.Getenv("MIDTRANS_SERVER_KEY"),
		IsProd:    os.Getenv("MIDTRANS_ENV") == "production",
	}
	a.paymentGw = payment_gateway.NewMidtransGateway(a.midtransConfig)
	a.payoutGw = payment_gateway.NewUnavailablePayoutGateway()
	a.refundGw = payment_gateway.NewWalletRefundGateway(os.Getenv("PAYMENT_SERVICE_URL"), a.pgRepo)

	// Feature Flags
	a.flagReader = featureflags.NewFlagReader(a.db, a.readDB, a.rdb)
	a.closers = append(a.closers, func() { a.flagReader.Close() })

	// Infrastructure
	a.eb = eventbus.NewRedisEventBus(a.rdb)

	a.rabbitmqURL = os.Getenv("RABBITMQ_URL")
	if a.rabbitmqURL == "" {
		if isProductionRuntime() {
			log.Fatal("RABBITMQ_URL is required in production")
		}
		a.rabbitmqURL = "amqp://guest:guest@localhost:5672/"
	}

	a.rabbitQueue, a.err = queue.NewRabbitMQQueue(a.rabbitmqURL)
	if a.err != nil {
		log.Printf("Warning: Failed to connect to RabbitMQ: %v. Running without task queue.", a.err)
	} else {
		a.tq = a.rabbitQueue
		a.closers = append(a.closers, func() { a.rabbitQueue.Close() })
	}

	a.notifRepo = repository.NewPostgresNotificationRepo(sqlx.NewDb(a.db, "postgres"))
	a.communicationRepo = repository.NewCommunicationRepository(sqlx.NewDb(a.db, "postgres"))
	a.trackingRepo = repository.NewPostgresTrackingRepo(sqlx.NewDb(a.db, "postgres"))
	a.sosRepo = repository.NewPostgresSosRepo(sqlx.NewDb(a.db, "postgres"))
	a.ridePricingRepo = repository.NewPostgresRidePricingRepo(sqlx.NewDb(a.db, "postgres"), sqlx.NewDb(a.readDB, "postgres"))
	a.rideVehicleRepo = repository.NewPostgresRideVehicleRepo(sqlx.NewDb(a.db, "postgres"), sqlx.NewDb(a.readDB, "postgres"))
	a.rideReceiptRepo = repository.NewPostgresRideReceiptRepo(a.readDB)
	a.rideLedgerSeparationRepo = repository.NewPostgresRideLedgerSeparationRepo(a.readDB)
	a.chatRepo = repository.NewChatRepository(sqlx.NewDb(a.db, "postgres"))

	if a.rabbitmqURL != "" {
		dp, err := queue.NewGPSDatalakePublisher(a.rabbitmqURL)
		if err != nil {
			log.Printf("Warning: Failed to connect to RabbitMQ for Datalake Publisher: %v", err)
		} else {
			a.datalakePub = dp
			a.closers = append(a.closers, func() { dp.Close() })
		}
	}

}
