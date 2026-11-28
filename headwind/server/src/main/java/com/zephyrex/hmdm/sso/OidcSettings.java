// SPDX-License-Identifier: AGPL-3.0-or-later

package com.zephyrex.hmdm.sso;

import javax.servlet.ServletContext;

/**
 * <p>OpenID Connect settings, read from the web application's context parameters:</p>
 * <ul>
 *   <li>{@code oidc.issuer}: the provider's issuer URL (discovery is read from
 *   {@code <issuer>/.well-known/openid-configuration}).</li>
 *   <li>{@code oidc.client.id}, {@code oidc.client.secret}: the confidential client.</li>
 *   <li>{@code oidc.redirect.uri}: this server's callback, {@code <base.url>/rest/public/sso/oidc/callback}.</li>
 *   <li>{@code oidc.login.claim}: the ID token claim matched against a Headwind login or email
 *   (default {@code preferred_username}, then {@code email}).</li>
 *   <li>{@code oidc.scopes}: requested scopes (default {@code openid profile email}).</li>
 * </ul>
 * <p>SSO is enabled when the issuer, client id, client secret and redirect URI are all set.</p>
 */
public class OidcSettings {

    private final String issuer;
    private final String clientId;
    private final String clientSecret;
    private final String redirectUri;
    private final String loginClaim;
    private final String scopes;

    public OidcSettings(ServletContext context) {
        this.issuer = trimTrailingSlash(param(context, "oidc.issuer", null));
        this.clientId = param(context, "oidc.client.id", null);
        this.clientSecret = param(context, "oidc.client.secret", null);
        this.redirectUri = param(context, "oidc.redirect.uri", null);
        this.loginClaim = param(context, "oidc.login.claim", "preferred_username");
        this.scopes = param(context, "oidc.scopes", "openid profile email");
    }

    private static String param(ServletContext context, String name, String fallback) {
        String value = context == null ? null : context.getInitParameter(name);
        if (value == null || value.trim().isEmpty()) {
            return fallback;
        }
        return value.trim();
    }

    private static String trimTrailingSlash(String value) {
        if (value != null && value.endsWith("/")) {
            return value.substring(0, value.length() - 1);
        }
        return value;
    }

    public boolean isEnabled() {
        return issuer != null && clientId != null && clientSecret != null && redirectUri != null;
    }

    public String getIssuer() {
        return issuer;
    }

    public String getClientId() {
        return clientId;
    }

    public String getClientSecret() {
        return clientSecret;
    }

    public String getRedirectUri() {
        return redirectUri;
    }

    public String getLoginClaim() {
        return loginClaim;
    }

    public String getScopes() {
        return scopes;
    }
}
