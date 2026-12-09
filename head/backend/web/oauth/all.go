package oauth

import (
	_ "github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/oauth/factory"
	_ "github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/oauth/generic"
	_ "github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/oauth/github"
	_ "github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/oauth/qq"
)

//empty function to ensure all OIDC providers are registered
