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
	return nil
}

func (t *ExampleHostService) StopAsync(*threading.CancellationToken) threading.Task {
	return nil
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
		options.SetLevel(logging.INFORMATION, true)
		options.SetLevel(logging.WARNING, true)
		options.SetLevel(logging.DEBUG, false)
	})
	// build the Host of application
	h := builder.Build()
	// run and blocking thread
	h.Run()
}
