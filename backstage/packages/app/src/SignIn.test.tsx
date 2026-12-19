import { render, screen } from '@testing-library/react';
import App from './App';

// Production's sign-in is Kanidm's (the backend's provider oidc, packages/backend/src/auth): never the default page's
// Guest, which the backend does not enable
describe('sign-in page', () => {
  it('offers Kanidm, not Guest', async () => {
    process.env = {
      NODE_ENV: 'test',
      APP_CONFIG: [
        {
          data: {
            app: { title: 'Test' },
            backend: { baseUrl: 'http://localhost:7007' },
            auth: { environment: 'production' },
            techdocs: {
              storageUrl: 'http://localhost:7007/api/techdocs/static/docs',
            },
          },
          context: 'test',
        },
      ] as any,
    };

    render(App.createRoot());

    expect(
      await screen.findByText('Kanidm', {}, { timeout: 10000 }),
    ).toBeInTheDocument();
    expect(screen.queryByText('Guest')).not.toBeInTheDocument();
  }, 30000);
});
