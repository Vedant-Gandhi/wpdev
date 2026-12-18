package project

// Addon pairs a service, as ddev names it in a project's status, with the
// add-on that provides it.
type Addon struct {
	Service string
	Name    string
}

// Addons lists the optional add-ons wpdev can manage.
var Addons = []Addon{
	{Service: "phpmyadmin", Name: "ddev/ddev-phpmyadmin"},
	{Service: "redis", Name: "ddev/ddev-redis"},
	{Service: "elasticsearch", Name: "ddev/ddev-elasticsearch"},
}

// AddonFor returns the add-on providing service, or "" if wpdev has none.
func AddonFor(service string) string {
	for _, a := range Addons {
		if a.Service == service {
			return a.Name
		}
	}
	return ""
}

// SetService records whether service is installed. Unknown names are ignored.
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
