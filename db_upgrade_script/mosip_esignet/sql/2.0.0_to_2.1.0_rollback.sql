-- This Source Code Form is subject to the terms of the Mozilla Public
-- License, v. 2.0. If a copy of the MPL was not distributed with this
-- file, You can obtain one at https://mozilla.org/MPL/2.0/.

\c mosip_esignet

-- Drop the table created in 2.1.0 (its wallet rows go with it).
DROP TABLE IF EXISTS esignet.verifier_client_config;
