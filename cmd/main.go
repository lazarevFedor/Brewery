// Package main содержит функцию main(), которая является точкой входа в программу.
package main

import (
	"Brewery/internal/config"
	"Brewery/internal/http/handlers"
	"Brewery/internal/http/middleware"
	"Brewery/internal/http/routers"
	"Brewery/internal/repository/class"
	"Brewery/internal/repository/constraint"
	"Brewery/internal/repository/customer"
	"Brewery/internal/repository/material"
	"Brewery/internal/repository/operation"
	"Brewery/internal/repository/order"
	"Brewery/internal/repository/product"
	"Brewery/internal/usecase"
	"Brewery/migrator"
	"Brewery/pkg/logger"
	"Brewery/pkg/postgres"
	"context"
	"errors"
	"fmt"
	"os/signal"
	"syscall"

	"github.com/gin-contrib/graceful"
	"github.com/gin-gonic/gin"
	cors "github.com/rs/cors/wrapper/gin"
)

const devMode = true

// main является точкой входа в программу.
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	ctx, err := logger.NewLoggerContext(ctx, devMode)
	if err != nil {
		panic(fmt.Errorf("failed to create logger context: %w", err))
	}

	log, ok := logger.GetLoggerFromCtx(ctx)
	if !ok {
		panic("logger not found in context")
	}

	cfg := config.NewAppConfig()
	if cfg == nil {
		panic(errors.New("failed to create config"))
	}

	pool, err := postgres.NewPool(ctx, cfg.Postgres)
	if err != nil {
		panic(fmt.Errorf("failed to create postgres pool: %w", err))
	}
	defer pool.Close()

	if err = migrator.Up(pool); err != nil {
		panic(fmt.Errorf("failed to migrate: %w", err))
	}

	classRepo := class.NewClassRepository(pool)
	productRepo := product.NewRepository(pool)
	materialRepo := material.NewRepository(pool)
	historyRepo := usecase.NewHistoryRecordRepository(pool)
	enumParametersRepo := usecase.NewEnumParametersRepository(pool)
	enumValuesRepo := usecase.NewEnumValuesRepository(pool)
	rangeParametersRepo := usecase.NewRangeParametersRepository(pool)
	classParametersRepo := usecase.NewClassParametersRepository(pool)
	aggregateRepo := usecase.NewAggregateRepository(pool)
	equipmentRepo := usecase.NewEquipmentRepository(pool)
	operationRepo := operation.NewRepository(pool)

	customerRepo := customer.NewRepository(pool)
	orderRepo := order.NewRepository(pool)
	constraintsRepo := constraint.NewRepository(pool)

	classService := usecase.NewClassService(classRepo, classParametersRepo)
	productService := usecase.NewProductService(productRepo, enumValuesRepo, classParametersRepo, classRepo, materialRepo)
	materialService := usecase.NewMaterialService(materialRepo, productRepo)
	bomService := usecase.NewBOMService(materialRepo)
	historyService := usecase.NewHistoryService(historyRepo)
	enumParametersService := usecase.NewEnumParametersService(enumParametersRepo, constraintsRepo)
	enumValuesService := usecase.NewEnumValuesService(enumValuesRepo, constraintsRepo)
	rangeParametersService := usecase.NewRangeParametersService(rangeParametersRepo, constraintsRepo)
	aggregateService := usecase.NewAggregateService(aggregateRepo)
	equipmentService := usecase.NewEquipmentService(equipmentRepo)
	operationService := usecase.NewOperationService(operationRepo, materialRepo, productRepo, classRepo, classParametersRepo, enumValuesRepo)
	customerService := usecase.NewCustomerService(customerRepo)
	orderService := usecase.NewOrderService(orderRepo, productRepo)
	constraintsService := usecase.NewConstraintsService(constraintsRepo)

	engine := gin.New()
	engine.Use(gin.Recovery())
	engine.Use(func(c *gin.Context) {
		ctxWithLogger := logger.NewContextWithLogger(c.Request.Context(), log)
		c.Request = c.Request.WithContext(ctxWithLogger)
		c.Next()
	})
	engine.Use(middleware.RequestContextMiddleware())
	engine.Use(middleware.MetricsMiddleware())
	engine.Use(cors.New(cors.Options{
		AllowOriginFunc: func(origin string) bool {
			return true
		},
		AllowedMethods: []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders: []string{"Origin", "Content-Type", "Authorization"},
	}))

	router, err := graceful.New(
		engine,
		graceful.WithAddr(fmt.Sprintf(":%s", cfg.Port)),
		graceful.WithShutdownTimeout(graceful.DefaultShutdownTimeout),
	)
	if err != nil {
		panic(fmt.Errorf("failed to initialize router: %w", err))
	}
	defer router.Close()

	h := handlers.Handlers{
		ClassHandler:           handlers.NewClassHandlers(classService),
		ProductHandler:         handlers.NewProductHandlers(productService),
		ProductConfigHandler:   handlers.NewProductConfigHandlers(productService),
		ConfigurationHandler:   handlers.NewConfigurationHandlers(constraintsService),
		CustomerHandler:        handlers.NewCustomerHandlers(customerService),
		OrderHandler:           handlers.NewOrderHandlers(orderService),
		MaterialHandler:        handlers.NewMaterialHandlers(materialService),
		BOMHandler:             handlers.NewBOMHandlers(bomService),
		HistoryHandler:         handlers.NewHistoryHandlers(historyService),
		EnumParametersHandler:  handlers.NewEnumParametersHandlers(enumParametersService),
		EnumValuesHandler:      handlers.NewEnumValuesHandlers(enumValuesService),
		RangeParametersHandler: handlers.NewRangeParametersHandlers(rangeParametersService),
		AggregatesHandler:      handlers.NewAggregateHandlers(aggregateService),
		EquipmentHandler:       handlers.NewEquipmentHandlers(equipmentService),
		OperationHandler:       handlers.NewOperationHandlers(operationService),
		AuthHandler:            handlers.NewAuthHandlers(customerRepo),
	}

	routers.RegisterRouters(router.Engine, h)

	log.Info(ctx, fmt.Sprintf("server listening on port %s", cfg.Port))

	if err = router.RunWithContext(ctx); err != nil && !errors.Is(err, context.Canceled) {
		panic(fmt.Errorf("failed to run router: %w", err))
	}
}
