// SPDX-License-Identifier: AGPL-3.0-or-later

package com.zephyrex.hmdm.sso;

import com.hmdm.persistence.UnsecureDAO;
import com.hmdm.persistence.domain.User;
import com.hmdm.rest.resource.AuthResource;
import com.nimbusds.jwt.JWTClaimsSet;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;

import javax.inject.Inject;
import javax.inject.Singleton;
import javax.servlet.ServletContext;
import javax.servlet.http.HttpServletRequest;
import javax.servlet.http.HttpSession;
import javax.ws.rs.GET;
import javax.ws.rs.Path;
import javax.ws.rs.Produces;
import javax.ws.rs.QueryParam;
import javax.ws.rs.core.Context;
import javax.ws.rs.core.MediaType;
import javax.ws.rs.core.NewCookie;
import javax.ws.rs.core.Response;
import java.net.URI;
import java.util.Collections;

/**
 * <p>Single sign-on for the web console through an OpenID Connect provider (Authentik).</p>
 *
 * <p>{@code GET login} sends the browser to the provider; {@code GET callback} verifies the
 * returned ID token, matches it to an existing Headwind user by login or email, opens the session
 * exactly as a password login does ({@link AuthResource#completeLogin}) and returns to the
 * console. Accounts are not created here: a user must exist in Headwind first.</p>
 */
@Singleton
@Path("/public/sso/oidc")
public class OidcSsoResource {

    private static final Logger log = LoggerFactory.getLogger(OidcSsoResource.class);

    private static final String SESSION_STATE = "zmdm.oidc.state";
    private static final String SESSION_NONCE = "zmdm.oidc.nonce";
    private static final String SESSION_VERIFIER = "zmdm.oidc.verifier";

    private final AuthResource authResource;
    private final UnsecureDAO userDAO;
    private final OidcSettings settings;
    private final OidcClient client;

    @Inject
    public OidcSsoResource(AuthResource authResource, UnsecureDAO userDAO, ServletContext servletContext) {
        this.authResource = authResource;
        this.userDAO = userDAO;
        this.settings = new OidcSettings(servletContext);
        this.client = new OidcClient(settings);
    }

    /** Whether the console should offer the SSO button. */
    @GET
    @Path("/options")
    @Produces(MediaType.APPLICATION_JSON)
    public com.hmdm.rest.json.Response options() {
        return com.hmdm.rest.json.Response.OK(Collections.singletonMap("enabled", settings.isEnabled()));
    }

    @GET
    @Path("/login")
    public Response login(@Context HttpServletRequest req) {
        if (!settings.isEnabled()) {
            return Response.status(Response.Status.NOT_FOUND).build();
        }
        try {
            HttpSession session = req.getSession(true);
            String state = OidcClient.randomToken();
            String nonce = OidcClient.randomToken();
            String verifier = OidcClient.randomToken();
            session.setAttribute(SESSION_STATE, state);
            session.setAttribute(SESSION_NONCE, nonce);
            session.setAttribute(SESSION_VERIFIER, verifier);
            return Response.seeOther(URI.create(client.authorizationUrl(state, nonce, verifier))).build();
        } catch (Exception e) {
            log.error("OIDC login redirect failed", e);
            return toConsole(req, "sso_unavailable");
        }
    }

    @GET
    @Path("/callback")
    public Response callback(@QueryParam("code") String code,
                             @QueryParam("state") String state,
                             @QueryParam("error") String error,
                             @Context HttpServletRequest req) {
        if (!settings.isEnabled()) {
            return Response.status(Response.Status.NOT_FOUND).build();
        }
        HttpSession session = req.getSession(false);
        if (session == null) {
            return toConsole(req, "sso_failed");
        }
        String expectedState = (String) session.getAttribute(SESSION_STATE);
        String nonce = (String) session.getAttribute(SESSION_NONCE);
        String verifier = (String) session.getAttribute(SESSION_VERIFIER);
        session.removeAttribute(SESSION_STATE);
        session.removeAttribute(SESSION_NONCE);
        session.removeAttribute(SESSION_VERIFIER);
        if (error != null || code == null || state == null || expectedState == null || !expectedState.equals(state)) {
            log.warn("OIDC callback rejected (error={}, state ok={})", error, expectedState != null && expectedState.equals(state));
            return toConsole(req, "sso_failed");
        }
        try {
            JWTClaimsSet claims = client.exchange(code, verifier, nonce);
            User user = findUser(claims);
            if (user == null) {
                log.warn("OIDC sign-in for subject {} matches no Headwind user", claims.getSubject());
                return toConsole(req, "sso_no_account");
            }
            // Prevent session fixation: the authenticated session is a new one.
            session.invalidate();
            req.getSession(true);
            com.hmdm.rest.json.Response result = authResource.completeLogin(user, req, true);
            if (result.getStatus() != com.hmdm.rest.json.Response.ResponseStatus.OK) {
                return toConsole(req, "sso_failed");
            }
            String userJson = new ObjectMapper().writeValueAsString(result.getData());
            NewCookie cookie = new NewCookie("user", encodeURIComponent(userJson), cookiePath(req),
                    null, null, NewCookie.DEFAULT_MAX_AGE, req.isSecure());
            return Response.seeOther(URI.create(consolePath(req))).cookie(cookie).build();
        } catch (Exception e) {
            log.error("OIDC callback failed", e);
            return toConsole(req, "sso_failed");
        }
    }

    private User findUser(JWTClaimsSet claims) throws java.text.ParseException {
        String[] candidates = {
                claims.getStringClaim(settings.getLoginClaim()),
                claims.getStringClaim("email"),
        };
        for (String login : candidates) {
            if (login != null && !login.isEmpty()) {
                User user = userDAO.findByLoginOrEmail(login);
                if (user != null) {
                    return user;
                }
            }
        }
        return null;
    }

    private static String cookiePath(HttpServletRequest req) {
        String path = req.getContextPath();
        return path == null || path.isEmpty() ? "/" : path;
    }

    private static String consolePath(HttpServletRequest req) {
        return cookiePath(req).endsWith("/") ? cookiePath(req) : cookiePath(req) + "/";
    }

    private static Response toConsole(HttpServletRequest req, String reason) {
        return Response.seeOther(URI.create(consolePath(req) + "#/login?sso=" + reason)).build();
    }

    /** Matches JavaScript's encodeURIComponent, which the console's cookie reader reverses. */
    static String encodeURIComponent(String value) {
        return OidcClient.urlEncode(value)
                .replace("+", "%20")
                .replace("%21", "!")
                .replace("%27", "'")
                .replace("%28", "(")
                .replace("%29", ")")
                .replace("%7E", "~");
    }
}
