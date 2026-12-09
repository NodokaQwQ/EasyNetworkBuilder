package subtpl

import "github.com/MMWOrg/mmwX-plugins/proxyparser/substore"

// Keep the upstream compatibility checks for every other protocol/client. Only
// VLESS XHTTP in modern Mihomo bypasses the library's obsolete blanket filter.
func produceClient(prod substore.Producer, client string, proxies []substore.Proxy, outputType string) (any, error) {
	compatible := make([]substore.Proxy, 0, len(proxies))
	for _, p := range proxies {
		if substore.GetString(p, "network") == "xhttp" && (client != "mihomo" || substore.GetString(p, "type") != "vless") {
			continue
		}
		compatible = append(compatible, p)
	}
	proxies = compatible
	if client != "mihomo" {
		return prod.Produce(proxies, outputType, &substore.ProduceOptions{ClientCompatibilityMode: true})
	}
	result := []substore.Proxy{}
	for _, p := range proxies {
		value, err := prod.Produce([]substore.Proxy{p}, "internal", &substore.ProduceOptions{
			ClientCompatibilityMode: true,
			IncludeUnsupportedProxy: substore.GetString(p, "network") == "xhttp",
		})
		if err != nil {
			return nil, err
		}
		result = append(result, value.([]substore.Proxy)...)
	}
	return result, nil
}
