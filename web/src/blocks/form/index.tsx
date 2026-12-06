import { Form, type FormValue } from './Form';
import { plain } from '../../protocol/plain';

export const formPlain = plain('form', (_, d) => <Form value={d.value as FormValue} />);
