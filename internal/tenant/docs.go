// SPDX-License-Identifier: EUPL-1.2
// Copyright 2026.

package tenant

import (
	"encoding/json"
	"fmt"
	"strings"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	mijnbureauv1alpha1 "github.com/MinBZK/mijn-bureau-operator/api/v1alpha1"
)

const (
	clusterDomain = "cluster.local"

	pgImage = "ghcr.io/cloudnative-pg/postgresql:17.12-standard-bookworm"
)

// PGClusterName is the tenant PostgreSQL cluster name.
func PGClusterName(mb *mijnbureauv1alpha1.MijnBureau) string {
	return mb.Name + "-pg"
}

// SeaweedFSName is the tenant object store name.
func SeaweedFSName(mb *mijnbureauv1alpha1.MijnBureau) string {
	return mb.Name + "-seaweedfs"
}

// DocsHost is the docs public hostname.
func DocsHost(mb *mijnbureauv1alpha1.MijnBureau) string {
	return "docs." + mb.Spec.Domain
}

func baseURL(mb *mijnbureauv1alpha1.MijnBureau, host string) string {
	return fmt.Sprintf("https://%s.%s", host, mb.Spec.Domain)
}

// KeycloakAdminSecretName is the copied admin Secret in the tenant namespace.
func KeycloakAdminSecretName(mb *mijnbureauv1alpha1.MijnBureau) string {
	return mb.Name + "-keycloak-admin"
}

// RealmName returns the tenant realm.
func RealmName(mb *mijnbureauv1alpha1.MijnBureau, platform *mijnbureauv1alpha1.MijnBureauPlatform) string {
	prefix := platform.Spec.Identity.Keycloak.RealmPrefix
	if prefix == "" {
		prefix = "mb-"
	}
	return prefix + mb.Name
}

// KeycloakIssuer returns the issuer URL for a realm.
func KeycloakIssuer(mb *mijnbureauv1alpha1.MijnBureau, platform *mijnbureauv1alpha1.MijnBureauPlatform, realm string) string {
	base := strings.TrimSuffix(platform.Spec.Identity.Keycloak.URL, "/")
	if base == "" {
		base = "https://id." + mb.Spec.Domain
	}
	return base + "/realms/" + realm
}

func serviceFQDN(namespace, service string) string {
	return fmt.Sprintf("%s.%s.svc.%s", service, namespace, clusterDomain)
}

// DocsSecrets holds the derived per-app secrets.
type DocsSecrets struct {
	DBPassword        string
	DBAdminPassword   string
	CachePassword     string
	S3Secret          string
	DjangoSecret      string
	OIDCClientSecret  string
	YProviderKey      string
	ServerToken       string
	SuperUserEmail    string
	SuperUserPassword string
}

// DeriveDocsSecrets derives the docs secrets from the tenant seed.
func DeriveDocsSecrets(mb *mijnbureauv1alpha1.MijnBureau, seed []byte) DocsSecrets {
	return DocsSecrets{
		DBPassword:        DeriveSecret(seed, "docs", "database", "password"),
		DBAdminPassword:   DeriveSecret(seed, "docs", "database", "admin"),
		CachePassword:     DeriveSecret(seed, "docs", "cache", "password"),
		S3Secret:          DeriveSecret(seed, "docs", "objectstore", "secret"),
		DjangoSecret:      DeriveSecret(seed, "docs", "django", "secret"),
		OIDCClientSecret:  DeriveSecret(seed, "docs", "oidc", "client-secret"),
		YProviderKey:      DeriveSecret(seed, "docs", "yprovider", "key"),
		ServerToken:       DeriveSecret(seed, "docs", "server-to-server", "token"),
		SuperUserEmail:    "admin@" + mb.Spec.Domain,
		SuperUserPassword: DeriveSecret(seed, "docs", "superuser", "password"),
	}
}

// DocsCredentialsValues returns the cnpg-cluster-credentials values for docs.
func DocsCredentialsValues(mb *mijnbureauv1alpha1.MijnBureau, secrets DocsSecrets) map[string]any {
	return map[string]any{
		"name":          PGClusterName(mb),
		"database":      "docs",
		"owner":         "docs",
		"password":      secrets.DBPassword,
		"adminPassword": secrets.DBAdminPassword,
		"external":      false,
	}
}

// DocsClusterValues returns the CNPG cluster values for the tenant.
func DocsClusterValues(mb *mijnbureauv1alpha1.MijnBureau) map[string]any {
	name := PGClusterName(mb)
	return map[string]any{
		"fullnameOverride": name,
		"type":             "postgresql",
		"version":          map[string]any{"postgresql": "17"},
		"mode":             "standalone",
		"cluster": map[string]any{
			"imageName":             pgImage,
			"instances":             1,
			"enableSuperuserAccess": true,
			"enablePDB":             false,
			"superuserSecret":       name + "-superuser",
			"storage": map[string]any{
				"size": "8Gi",
			},
			"initdb": map[string]any{
				"database": "docs",
				"owner":    "docs",
				"secret":   map[string]any{"name": name + "-app"},
				"postInitApplicationSQL": []string{
					"CREATE EXTENSION IF NOT EXISTS pg_trgm;",
					"CREATE EXTENSION IF NOT EXISTS unaccent;",
				},
			},
		},
		"databases": []map[string]any{
			{"name": "yhub", "owner": "docs"},
		},
		"backups": map[string]any{"enabled": false},
	}
}

// DocsSeaweedFSValues returns the tenant object store values.
func DocsSeaweedFSValues(mb *mijnbureauv1alpha1.MijnBureau, secrets DocsSecrets) map[string]any {
	return map[string]any{
		"fullnameOverride": SeaweedFSName(mb),
		"auth": map[string]any{
			"enabled":   true,
			"accessKey": "admin",
			"secretKey": secrets.S3Secret,
		},
		"persistence": map[string]any{"size": "8Gi"},
		"server": map[string]any{
			"externalUrl":    "",
			"allowedOrigins": baseURL(mb, "docs"),
		},
		"buckets": []map[string]any{{"name": "docs", "versioning": "Enabled"}},
		"ingress": map[string]any{"enabled": false},
	}
}

// DocsValkeyValues returns the docs Valkey values.
func DocsValkeyValues(secrets DocsSecrets) map[string]any {
	return map[string]any{
		"fullnameOverride": "docs-valkey",
		"auth": map[string]any{
			"enabled": true,
			"aclUsers": map[string]any{
				"default": map[string]any{
					"permissions": "~* &* +@all",
					"password":    secrets.CachePassword,
				},
			},
		},
		"dataStorage": map[string]any{
			"enabled":       true,
			"requestedSize": "1Gi",
			"accessModes":   []string{"ReadWriteOnce"},
		},
		"metrics": map[string]any{"enabled": false},
	}
}

// DocsValues returns the docs chart values for a tenant.
func DocsValues(mb *mijnbureauv1alpha1.MijnBureau, secrets DocsSecrets, platform *mijnbureauv1alpha1.MijnBureauPlatform) map[string]any {
	control := ControlNamespace(mb.Name)
	pghost := serviceFQDN(control, PGClusterName(mb)+"-rw")
	s3host := serviceFQDN(control, SeaweedFSName(mb))
	realm := RealmName(mb, platform)
	issuer := KeycloakIssuer(mb, platform, realm)
	docsURL := baseURL(mb, "docs")

	return map[string]any{
		"global": map[string]any{
			"domain": mb.Spec.Domain,
			"hostname": map[string]any{
				"docs":       "docs",
				"branding":   "branding",
				"bureaublad": "bureaublad",
				"find":       "find",
			},
			"tls": map[string]any{"enabled": true},
			"security": map[string]any{
				"allowInsecureImages": true,
			},
			"defaultLocale":   "nl",
			"resourcesPreset": "nano",
		},
		"clusterDomain": clusterDomain,
		"cluster": map[string]any{
			"routingMode": "none",
			"ingress": map[string]any{
				"type":      "none",
				"className": "",
			},
			"gateway": map[string]any{},
			"tls":     map[string]any{"selfSigned": false},
		},
		"secrets": map[string]any{"external": false},
		"commonLabels": map[string]any{
			"app.kubernetes.io/part-of": "docs",
		},
		"backend": map[string]any{
			"networkPolicy": map[string]any{"enabled": false},
			"envVars": map[string]any{
				"DB_ENGINE":                                 "django.db.backends.postgresql_psycopg2",
				"DB_HOST":                                   pghost,
				"DB_PORT":                                   "5432",
				"DB_NAME":                                   "docs",
				"DB_USER":                                   "docs",
				"DB_PASSWORD":                               secrets.DBPassword,
				"DJANGO_SECRET_KEY":                         secrets.DjangoSecret,
				"DJANGO_CONFIGURATION":                      "Production",
				"DJANGO_SETTINGS_MODULE":                    "impress.settings",
				"DJANGO_ALLOWED_HOSTS":                      fmt.Sprintf("%s.%s,docs-backend", "docs", mb.Spec.Domain),
				"DJANGO_CORS_ALLOWED_ORIGINS":               docsURL,
				"DJANGO_CSRF_TRUSTED_ORIGINS":               docsURL,
				"DJANGO_EMAIL_BACKEND":                      "django.core.mail.backends.console.EmailBackend",
				"DJANGO_SERVER_TO_SERVER_API_TOKENS":        secrets.ServerToken,
				"REDIS_URL":                                 fmt.Sprintf("redis://default:%s@docs-valkey:6379/1", secrets.CachePassword),
				"DJANGO_CELERY_BROKER_URL":                  fmt.Sprintf("redis://default:%s@docs-valkey:6379/1", secrets.CachePassword),
				"AWS_S3_ENDPOINT_URL":                       "http://" + s3host + ":8333",
				"AWS_S3_ACCESS_KEY_ID":                      "admin",
				"AWS_S3_SECRET_ACCESS_KEY":                  secrets.S3Secret,
				"AWS_STORAGE_BUCKET_NAME":                   "docs",
				"AWS_S3_REGION_NAME":                        "eu-west-1",
				"AWS_S3_SIGNATURE_VERSION":                  "s3v4",
				"LOGIN_REDIRECT_URL":                        docsURL,
				"LOGOUT_REDIRECT_URL":                       baseURL(mb, "bureaublad"),
				"MEDIA_BASE_URL":                            docsURL,
				"OIDC_RP_CLIENT_ID":                         "docs",
				"OIDC_RP_CLIENT_SECRET":                     secrets.OIDCClientSecret,
				"OIDC_RP_SIGN_ALGO":                         "RS256",
				"OIDC_RP_SCOPES":                            "openid email",
				"OIDC_OP_JWKS_ENDPOINT":                     issuer + "/protocol/openid-connect/certs",
				"OIDC_OP_AUTHORIZATION_ENDPOINT":            issuer + "/protocol/openid-connect/auth",
				"OIDC_OP_TOKEN_ENDPOINT":                    issuer + "/protocol/openid-connect/token",
				"OIDC_OP_USER_ENDPOINT":                     issuer + "/protocol/openid-connect/userinfo",
				"OIDC_OP_LOGOUT_ENDPOINT":                   issuer + "/protocol/openid-connect/logout",
				"OIDC_OP_INTROSPECTION_ENDPOINT":            issuer + "/protocol/openid-connect/token/introspect",
				"OIDC_OP_URL":                               issuer,
				"OIDC_USE_NONCE":                            "true",
				"OIDC_STORE_ID_TOKEN":                       "true",
				"OIDC_REDIRECT_REQUIRE_HTTPS":               "true",
				"OIDC_REDIRECT_ALLOWED_HOSTS":               fmt.Sprintf("[%s]", docsURL),
				"OIDC_ALLOW_DUPLICATE_EMAILS":               "false",
				"OIDC_CREATE_USER":                          "false",
				"OIDC_FALLBACK_TO_EMAIL_FOR_IDENTIFICATION": "true",
				"OIDC_USERINFO_FULLNAME_FIELDS":             "given_name,family_name",
				"OIDC_USERINFO_SHORTNAME_FIELD":             "name",
				"OIDC_RS_CLIENT_ID":                         "docs",
				"OIDC_RS_CLIENT_SECRET":                     secrets.OIDCClientSecret,
				"OIDC_RS_ALLOWED_AUDIENCES":                 "",
				"FRONTEND_CSS_URL":                          "",
				"FRONTEND_SILENT_LOGIN_ENABLED":             "true",
				"FRONTEND_HOMEPAGE_FEATURE_ENABLED":         "false",
				"COLLABORATION_WS_URL":                      "wss://" + DocsHost(mb) + "/collaboration/ws/v1/docs",
				"CONVERSION_API_CONTENT_FIELD":              "content",
				"CONVERSION_API_ENDPOINT":                   "convert",
				"CONVERSION_API_SECURE":                     "false",
				"CONVERSION_UPLOAD_ENABLED":                 "true",
				"DOCSPEC_API_URL":                           "http://docs-docspec:4000/conversion",
				"JWT_PRIVATE_KEY_FILE":                      "/data/jwt/private.pem",
				"YHUB_API_BASE_URL":                         "http://docs-yhub:443",
				"YHUB_ORG":                                  "docs",
				"Y_PROVIDER_API_BASE_URL":                   "http://docs-y-provider:443/api/",
				"Y_PROVIDER_API_KEY":                        secrets.YProviderKey,
				"LANGUAGE_CODE":                             "nl",
				"PYTHONPATH":                                "/app",
				"SENTRY_DSN":                                "",
				"SESSION_COOKIE_AGE":                        "43200",
				"THEME_CUSTOMIZATION_CACHE_TIMEOUT":         "600",
				"USER_OIDC_ESSENTIAL_CLAIMS":                "",
			},
			"jobs": map[string]any{
				"jobs": []map[string]any{
					{
						"name":   "migrate",
						"weight": "-10",
						"command": []string{
							"/bin/sh",
							"-c",
							"while ! python manage.py check --database default > /dev/null 2>&1; do echo 'Database not ready'; sleep 2; done; python manage.py migrate --no-input",
						},
						"restartPolicy": "OnFailure",
					},
				},
			},
		},
		"frontend": map[string]any{
			"networkPolicy": map[string]any{"enabled": false},
		},
		"celery": map[string]any{
			"networkPolicy": map[string]any{"enabled": false},
		},
		"yhub": map[string]any{
			"enabled":       true,
			"networkPolicy": map[string]any{"enabled": false},
			"envVars": map[string]any{
				"REDIS":                          fmt.Sprintf("redis://default:%s@docs-valkey:6379/0", secrets.CachePassword),
				"REDIS_PREFIX":                   "yhub",
				"POSTGRES":                       fmt.Sprintf("postgres://docs:%s@%s:5432/yhub", secrets.DBPassword, pghost),
				"COLLABORATION_BACKEND_BASE_URL": docsURL,
				"COLLABORATION_SERVER_ORIGIN":    docsURL,
				"YHUB_ORG":                       "docs",
				"Y_PROVIDER_API_KEY":             secrets.YProviderKey,
				"SOFT_MIGRATION":                 "false",
				"LEGACY_S3_ENDPOINT_URL":         "http://" + s3host + ":8333",
				"LEGACY_S3_ACCESS_KEY_ID":        "admin",
				"LEGACY_S3_SECRET_ACCESS_KEY":    secrets.S3Secret,
				"LEGACY_S3_BUCKET_NAME":          "docs",
				"LEGACY_S3_REGION_NAME":          "eu-west-1",
				"YHUB_JWT_PRIVATE_KEY_FILE":      "/data/jwt/yhub-private.pem",
			},
		},
		"yProvider": map[string]any{
			"networkPolicy": map[string]any{"enabled": false},
			"configuration": map[string]any{
				"api": map[string]any{"key": secrets.YProviderKey},
			},
		},
		"docspec": map[string]any{
			"networkPolicy": map[string]any{"enabled": false},
		},
		"jwtKeys": map[string]any{
			"enabled": true,
		},
	}
}

// KeycloakAdminUser returns the configured admin username.
func KeycloakAdminUser(platform *mijnbureauv1alpha1.MijnBureauPlatform) string {
	if platform.Spec.Identity.Keycloak.AdminUser == "" {
		return "admin"
	}
	return platform.Spec.Identity.Keycloak.AdminUser
}

// KeycloakAdminSecretKey returns the configured admin secret key.
func KeycloakAdminSecretKey(platform *mijnbureauv1alpha1.MijnBureauPlatform) string {
	if platform.Spec.Identity.Keycloak.AdminSecretKey == "" {
		return "admin-password"
	}
	return platform.Spec.Identity.Keycloak.AdminSecretKey
}

// DesiredKeycloakAdminSecret copies the platform admin password into the tenant.
func DesiredKeycloakAdminSecret(mb *mijnbureauv1alpha1.MijnBureau, password string) *corev1.Secret {
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      KeycloakAdminSecretName(mb),
			Namespace: ControlNamespace(mb.Name),
			Labels:    TenantLabels(mb.Name),
		},
		Type: corev1.SecretTypeOpaque,
		StringData: map[string]string{
			"admin-password": password,
		},
	}
}

// KeycloakRealmValues returns the keycloak-config-cli values for the tenant realm.
func KeycloakRealmValues(mb *mijnbureauv1alpha1.MijnBureau, secrets DocsSecrets, platform *mijnbureauv1alpha1.MijnBureauPlatform) map[string]any {
	realm := RealmName(mb, platform)
	displayName := mb.Spec.DisplayName
	if displayName == "" {
		displayName = mb.Name
	}
	docsURL := baseURL(mb, "docs")

	docsClient := map[string]any{
		"clientId":                "docs",
		"name":                    "Docs",
		"enabled":                 true,
		"clientAuthenticatorType": "client-secret",
		"redirectUris":            []string{docsURL + "/api/v1.0/callback/", docsURL + "/api/v1.0/logout-callback/"},
		"webOrigins":              []string{docsURL},
		"standardFlowEnabled":     true,
		"publicClient":            false,
	}
	// Environment substitution placeholder, not a credential.
	docsClient["secret"] = "$(env:MB_CLIENT_SECRET_DOCS)" //nolint:gosec

	realmJSON, _ := json.MarshalIndent(map[string]any{
		"realm":               realm,
		"enabled":             true,
		"displayName":         displayName,
		"sslRequired":         "external",
		"registrationAllowed": false,
		"clients":             []map[string]any{docsClient},
	}, "", "  ")

	return map[string]any{
		"fullnameOverride": mb.Name + "-keycloak-realm",
		"keycloak": map[string]any{
			"url":               strings.TrimSuffix(platform.Spec.Identity.Keycloak.URL, "/"),
			"user":              KeycloakAdminUser(platform),
			"existingSecret":    KeycloakAdminSecretName(mb),
			"existingSecretKey": "admin-password",
		},
		"secrets":                      map[string]any{"external": false},
		"serviceAccountName":           "default",
		"automountServiceAccountToken": false,
		"networkPolicy":                map[string]any{"enabled": false},
		"resourcesPreset":              "nano",
		"job": map[string]any{
			"backoffLimit":            1,
			"ttlSecondsAfterFinished": 300,
			"hookWeight":              "5",
		},
		"import": map[string]any{
			"filesLocations":           "/config/*",
			"varSubstitutionEnabled":   true,
			"availabilityCheckEnabled": true,
			"availabilityCheckTimeout": "300s",
			"files":                    map[string]any{"realm.json": string(realmJSON)},
			"secrets":                  map[string]any{"MB_CLIENT_SECRET_DOCS": secrets.OIDCClientSecret},
		},
	}
}
