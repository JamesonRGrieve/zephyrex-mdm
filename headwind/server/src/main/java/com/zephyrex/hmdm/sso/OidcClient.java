// SPDX-License-Identifier: AGPL-3.0-or-later

package com.zephyrex.hmdm.sso;

import com.nimbusds.jose.JWSAlgorithm;
import com.nimbusds.jose.jwk.source.JWKSource;
import com.nimbusds.jose.jwk.source.RemoteJWKSet;
import com.nimbusds.jose.proc.JWSVerificationKeySelector;
import com.nimbusds.jose.proc.SecurityContext;
import com.nimbusds.jose.util.JSONObjectUtils;
import com.nimbusds.jwt.JWTClaimsSet;
import com.nimbusds.jwt.proc.DefaultJWTClaimsVerifier;
import com.nimbusds.jwt.proc.DefaultJWTProcessor;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.security.SecureRandom;
import java.util.Arrays;
import java.util.Base64;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.Map;

/**
 * <p>A minimal OpenID Connect authorization-code client with PKCE: provider discovery, the
 * authorization redirect, the token exchange and ID token verification (signature against the
 * provider's JWKS, issuer, audience, expiry and nonce).</p>
 */
public class OidcClient {

    private static final int TIMEOUT_MS = 10000;
    private static final SecureRandom RANDOM = new SecureRandom();

    private final OidcSettings settings;
    private volatile Discovery discovery;

    public OidcClient(OidcSettings settings) {
        this.settings = settings;
    }

    private static final class Discovery {
        final String authorizationEndpoint;
        final String tokenEndpoint;
        final DefaultJWTProcessor<SecurityContext> processor;

        Discovery(String authorizationEndpoint, String tokenEndpoint, DefaultJWTProcessor<SecurityContext> processor) {
            this.authorizationEndpoint = authorizationEndpoint;
            this.tokenEndpoint = tokenEndpoint;
            this.processor = processor;
        }
    }

    private Discovery discovery() throws IOException {
        Discovery d = discovery;
        if (d != null) {
            return d;
        }
        synchronized (this) {
            if (discovery != null) {
                return discovery;
            }
            try {
                String body = get(settings.getIssuer() + "/.well-known/openid-configuration");
                Map<String, Object> doc = JSONObjectUtils.parse(body);
                String issuer = JSONObjectUtils.getString(doc, "issuer");
                if (!settings.getIssuer().equals(trimTrailingSlash(issuer))) {
                    throw new IOException("OIDC discovery issuer " + issuer + " does not match " + settings.getIssuer());
                }
                JWKSource<SecurityContext> keys = new RemoteJWKSet<>(new URL(JSONObjectUtils.getString(doc, "jwks_uri")));
                DefaultJWTProcessor<SecurityContext> processor = new DefaultJWTProcessor<>();
                processor.setJWSKeySelector(new JWSVerificationKeySelector<>(
                        new HashSet<>(Arrays.asList(JWSAlgorithm.RS256, JWSAlgorithm.RS384, JWSAlgorithm.RS512,
                                JWSAlgorithm.ES256, JWSAlgorithm.ES384, JWSAlgorithm.ES512)), keys));
                processor.setJWTClaimsSetVerifier(new DefaultJWTClaimsVerifier<>(
                        settings.getClientId(),
                        new JWTClaimsSet.Builder().issuer(issuer).build(),
                        new HashSet<>(Arrays.asList("sub", "iat", "exp", "nonce"))));
                discovery = new Discovery(
                        JSONObjectUtils.getString(doc, "authorization_endpoint"),
                        JSONObjectUtils.getString(doc, "token_endpoint"),
                        processor);
                return discovery;
            } catch (java.text.ParseException e) {
                throw new IOException("Malformed OIDC discovery document", e);
            }
        }
    }

    /** A random URL-safe value for state, nonce and the PKCE verifier. */
    public static String randomToken() {
        byte[] bytes = new byte[32];
        RANDOM.nextBytes(bytes);
        return Base64.getUrlEncoder().withoutPadding().encodeToString(bytes);
    }

    /** The PKCE S256 challenge for a verifier. */
    public static String pkceChallenge(String verifier) {
        try {
            byte[] digest = MessageDigest.getInstance("SHA-256").digest(verifier.getBytes(StandardCharsets.US_ASCII));
            return Base64.getUrlEncoder().withoutPadding().encodeToString(digest);
        } catch (NoSuchAlgorithmException e) {
            throw new IllegalStateException(e);
        }
    }

    /** The URL to send the browser to for sign-in. */
    public String authorizationUrl(String state, String nonce, String codeVerifier) throws IOException {
        Map<String, String> query = new LinkedHashMap<>();
        query.put("response_type", "code");
        query.put("client_id", settings.getClientId());
        query.put("redirect_uri", settings.getRedirectUri());
        query.put("scope", settings.getScopes());
        query.put("state", state);
        query.put("nonce", nonce);
        query.put("code_challenge", pkceChallenge(codeVerifier));
        query.put("code_challenge_method", "S256");
        String endpoint = discovery().authorizationEndpoint;
        return endpoint + (endpoint.contains("?") ? "&" : "?") + form(query);
    }

    /**
     * Exchanges an authorization code and returns the verified ID token claims.
     *
     * @throws IOException if the exchange fails or the ID token does not verify
     */
    public JWTClaimsSet exchange(String code, String codeVerifier, String expectedNonce) throws IOException {
        Discovery d = discovery();
        Map<String, String> params = new LinkedHashMap<>();
        params.put("grant_type", "authorization_code");
        params.put("code", code);
        params.put("redirect_uri", settings.getRedirectUri());
        params.put("client_id", settings.getClientId());
        params.put("client_secret", settings.getClientSecret());
        params.put("code_verifier", codeVerifier);
        String body = post(d.tokenEndpoint, form(params));
        try {
            Map<String, Object> tokens = JSONObjectUtils.parse(body);
            String idToken = JSONObjectUtils.getString(tokens, "id_token");
            if (idToken == null) {
                throw new IOException("Token response has no id_token");
            }
            JWTClaimsSet claims = d.processor.process(idToken, null);
            if (!expectedNonce.equals(claims.getStringClaim("nonce"))) {
                throw new IOException("ID token nonce mismatch");
            }
            return claims;
        } catch (java.text.ParseException | com.nimbusds.jose.proc.BadJOSEException | com.nimbusds.jose.JOSEException e) {
            throw new IOException("ID token rejected: " + e.getMessage(), e);
        }
    }

    private static String form(Map<String, String> values) {
        StringBuilder sb = new StringBuilder();
        for (Map.Entry<String, String> e : values.entrySet()) {
            if (sb.length() > 0) {
                sb.append('&');
            }
            sb.append(urlEncode(e.getKey())).append('=').append(urlEncode(e.getValue()));
        }
        return sb.toString();
    }

    static String urlEncode(String value) {
        try {
            return URLEncoder.encode(value, "UTF-8");
        } catch (java.io.UnsupportedEncodingException e) {
            throw new IllegalStateException(e);
        }
    }

    private static String trimTrailingSlash(String value) {
        if (value != null && value.endsWith("/")) {
            return value.substring(0, value.length() - 1);
        }
        return value;
    }

    private static String get(String url) throws IOException {
        HttpURLConnection conn = (HttpURLConnection) new URL(url).openConnection();
        conn.setConnectTimeout(TIMEOUT_MS);
        conn.setReadTimeout(TIMEOUT_MS);
        conn.setRequestProperty("Accept", "application/json");
        return read(conn);
    }

    private static String post(String url, String formBody) throws IOException {
        HttpURLConnection conn = (HttpURLConnection) new URL(url).openConnection();
        conn.setConnectTimeout(TIMEOUT_MS);
        conn.setReadTimeout(TIMEOUT_MS);
        conn.setRequestMethod("POST");
        conn.setDoOutput(true);
        conn.setRequestProperty("Content-Type", "application/x-www-form-urlencoded");
        conn.setRequestProperty("Accept", "application/json");
        try (OutputStream out = conn.getOutputStream()) {
            out.write(formBody.getBytes(StandardCharsets.UTF_8));
        }
        return read(conn);
    }

    private static String read(HttpURLConnection conn) throws IOException {
        int status = conn.getResponseCode();
        InputStream in = status >= 400 ? conn.getErrorStream() : conn.getInputStream();
        String body = "";
        if (in != null) {
            try (InputStream stream = in; ByteArrayOutputStream buf = new ByteArrayOutputStream()) {
                byte[] chunk = new byte[8192];
                int n;
                while ((n = stream.read(chunk)) != -1) {
                    buf.write(chunk, 0, n);
                }
                body = new String(buf.toByteArray(), StandardCharsets.UTF_8);
            }
        }
        if (status >= 400) {
            throw new IOException("OIDC provider returned HTTP " + status + " for " + conn.getURL());
        }
        return body;
    }
}
