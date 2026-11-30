package oauth

import (
	_ "github.com/NodokaQwQ/EasyNetworkBuilder/head/web/oauth/factory"
	_ "github.com/NodokaQwQ/EasyNetworkBuilder/head/web/oauth/generic"
	_ "github.com/NodokaQwQ/EasyNetworkBuilder/head/web/oauth/github"
	_ "github.com/NodokaQwQ/EasyNetworkBuilder/head/web/oauth/qq"
)

//empty function to ensure all OIDC providers are registered
