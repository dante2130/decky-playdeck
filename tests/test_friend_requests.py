import unittest
from unittest.mock import AsyncMock, call

from test_voice_mute import backend


class FriendRequestTests(unittest.IsolatedAsyncioTestCase):
    def setUp(self):
        self.plugin = backend.Plugin()
        self.url = f"{backend.USERS}/me/friends/123456"

    async def test_sends_new_request_with_post(self):
        self.plugin._api = AsyncMock(return_value={})
        self.assertEqual(await self.plugin.add_friend("123456"), "sent")
        self.plugin._api.assert_awaited_once_with(self.url, "POST", {"requestMessage": ""})

    async def test_conflict_checks_existing_relationship(self):
        for relation, expected in (("requesting", "sent"), ("friend", "friend")):
            with self.subTest(relation=relation):
                self.plugin._api = AsyncMock(side_effect=[
                    backend.PsnError(409), {"friendRelation": relation},
                ])
                self.assertEqual(await self.plugin.add_friend("123456"), expected)
                self.assertEqual(self.plugin._api.await_args_list, [
                    call(self.url, "POST", {"requestMessage": ""}), call(f"{self.url}/summary"),
                ])

    async def test_unrelated_conflict_remains_an_error(self):
        self.plugin._api = AsyncMock(side_effect=[
            backend.PsnError(409), {"friendRelation": "no"},
        ])
        with self.assertRaises(backend.PsnError):
            await self.plugin.add_friend("123456")
