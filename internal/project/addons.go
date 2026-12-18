package project

type Addon struct {
	Service string
	Name    string
}

var Addons = []Addon{
	{Service: "phpmyadmin", Name: "ddev/ddev-phpmyadmin"},
	{Service: "redis", Name: "ddev/ddev-redis"},
	{Service: "elasticsearch", Name: "ddev/ddev-elasticsearch"},
}

func AddonFor(service string) string {
	for _, a := range Addons {
		if a.Service == service {
			return a.Name
		}
	}
	return ""
}

func (m *Meta) SetService(service string, installed bool) {
	switch service {
	case "phpmyadmin":
		m.PHPMyAdmin = installed
	case "redis":
		m.Redis = installed
	case "elasticsearch":
		m.Elasticsearch = installed
	}
}
