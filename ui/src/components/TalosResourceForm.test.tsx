import React from 'react';
import { render, screen } from '@testing-library/react';
import TalosResourceForm from './TalosResourceForm';

// Jest loads the CommonJS build of js-yaml and makes up a default export for it.
// Webpack loads the ES module, which has none, so show the same exports here.
jest.mock('js-yaml', () => ({ __esModule: true, ...jest.requireActual('js-yaml') }));

test('renders the generated YAML', () => {
  render(<TalosResourceForm onApplySuccess={jest.fn()} onApplyError={jest.fn()} />);
  expect(screen.getByText(/^apiVersion: talos\.alperen\.cloud\/v1alpha1\nkind: TalosCluster\n/, {
    normalizer: text => text,
  })).toBeInTheDocument();
});
