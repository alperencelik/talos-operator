import { waitFor } from '@testing-library/react';
import * as webVitals from 'web-vitals';
import reportWebVitals from './reportWebVitals';

// The mock is generated from the real package, so it only has the functions that the package exports.
jest.mock('web-vitals');

test('registers the handler for each metric', async () => {
  const handler = () => {};
  reportWebVitals(handler);

  await waitFor(() => expect(webVitals.onTTFB).toHaveBeenCalledWith(handler));
  expect(webVitals.onCLS).toHaveBeenCalledWith(handler);
  expect(webVitals.onINP).toHaveBeenCalledWith(handler);
  expect(webVitals.onFCP).toHaveBeenCalledWith(handler);
  expect(webVitals.onLCP).toHaveBeenCalledWith(handler);
});
