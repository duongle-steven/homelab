import {
  ApiBlueprint,
  BackstageIdentityApi,
  configApiRef,
  createApiRef,
  createFrontendModule,
  discoveryApiRef,
  oauthRequestApiRef,
  OpenIdConnectApi,
  ProfileInfoApi,
  SessionApi,
} from '@backstage/frontend-plugin-api';
import { SignInPageBlueprint } from '@backstage/plugin-app-react';
import { OAuth2 } from '@backstage/core-app-api';

// The backend's provider oidc is Kanidm (app-config.yaml's auth.providers.oidc; the resolver in
// packages/backend/src/auth/identity.ts): only homelab-admins and homelab-editors get its token
export const kanidmAuthApiRef = createApiRef<
  OpenIdConnectApi & ProfileInfoApi & BackstageIdentityApi & SessionApi
>({ id: 'auth.kanidm' });

const kanidmAuthApi = ApiBlueprint.make({
  name: 'kanidm',
  params: defineParams =>
    defineParams({
      api: kanidmAuthApiRef,
      deps: {
        configApi: configApiRef,
        discoveryApi: discoveryApiRef,
        oauthRequestApi: oauthRequestApiRef,
      },
      factory: ({ configApi, discoveryApi, oauthRequestApi }) =>
        OAuth2.create({
          configApi,
          discoveryApi,
          oauthRequestApi,
          provider: { id: 'oidc', title: 'Kanidm', icon: () => null },
          environment: configApi.getOptionalString('auth.environment'),
          defaultScopes: ['openid', 'profile', 'email', 'groups'],
        }),
    }),
});

// Replaces the app's default sign-in page, which offers only Guest (the backend enables no guest provider)
const kanidmSignInPage = SignInPageBlueprint.make({
  params: {
    loader: async () => {
      const { SignInPage } = await import('@backstage/core-components');
      return props => (
        <SignInPage
          {...props}
          providers={[
            {
              id: 'oidc-auth-provider',
              title: 'Kanidm',
              message: 'Sign in with your homelab account (a passkey)',
              apiRef: kanidmAuthApiRef,
            },
          ]}
        />
      );
    },
  },
});

export const signInModule = createFrontendModule({
  pluginId: 'app',
  extensions: [kanidmAuthApi, kanidmSignInPage],
});
