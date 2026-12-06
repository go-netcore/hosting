package hosting

import (
	"github.com/go-netcore/configuration"
	"github.com/go-netcore/core/logging"
	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/ginject"
)

type ExampleHostService struct {
}

func (t *ExampleHostService) StartAsync(*threading.CancellationToken) threading.Task {
	return threading.CompletedTask()
}

func (t *ExampleHostService) StopAsync(*threading.CancellationToken) threading.Task {
	return threading.CompletedTask()
}

func ExampleCreateDefaultBuilder() {
	builder := CreateDefaultBuilder()
	// configure DI, configuration and logger
	builder.ConfigureServices(func(ctx IHostBuilderContext, services ginject.IServiceCollection) {
		// register Host services, must be implementation of IHostedService
		AddHostedService[*ExampleHostService](services)
	}).ConfigureAppConfiguration(func(ctx IHostBuilderContext, cfg configuration.IConfigurationBuilder) {
		// add your configuration file
		cfg.AddJsonFile("setting.json", false, false)
	}).ConfigureLogging(func(options *logging.Options) {
		options.SetLevel(logging.INFORMATION)
	})
	// build the Host of application
	h := builder.Build()
	// start asynchronously, then request shutdown and wait for completion
	runTask := h.RunAsync(nil)
	h.StopAsync(nil).Wait()
	runTask.Wait()
}
