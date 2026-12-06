import { Form, type FormValue } from './Form';
import { blockImpl } from '../blockImpl';
import { plain } from '../../protocol/plain';

export const formPlain = plain('form', (_, d) => <Form value={d.value as FormValue} />);
export const form = blockImpl(formPlain);
